package httpserver_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// captured is the log sink installed by captureLogs.
type captured struct{ bytes.Buffer }

func captureLogs(t *testing.T) *captured {
	t.Helper()
	buf := &captured{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// NFR-04: a full buyer and admin journey, with every notification failing and the error carrying the recipient,
// must not put personal data or bearer secrets in the logs.
func TestLogsHoldNoPersonalDataOrSecrets(t *testing.T) {
	logs := captureLogs(t)
	f := newFlowEnv(t, nil)
	f.Mail.SetFail(errors.New("smtp 550 rejected budi@example.com +6281234567890"))

	o := f.Order()
	approve := f.admin("POST", "/api/admin/orders/"+o.OrderID.String()+"/approve", `{}`)
	if approve.Code != 200 {
		t.Fatalf("approve must succeed although email fails (NTF-05): %d %s", approve.Code, approve.Body)
	}
	f.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"Wr0ng-Passw0rd-XYZ"}`, nil)
	f.do("POST", "/api/orders", `{not json`, map[string]string{"Idempotency-Key": "log-test-key-0000001"})
	f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil)
	f.do("GET", "/api/orders/track/"+strings.Repeat("z", 43), "", nil)

	out := logs.String()
	t.Run("[NFR-04] the failing notifications were logged at all", func(t *testing.T) {
		for _, want := range []string{"order email failed", "order notification failed"} {
			if !strings.Contains(out, want) {
				t.Errorf("log lacks %q, so this test proves nothing; log was:\n%s", want, out)
			}
		}
		if !strings.Contains(out, o.OrderNumber) {
			t.Errorf("log lacks the order number %s", o.OrderNumber)
		}
	})
	t.Run("[NFR-04] no personal data or secret appears in the log", func(t *testing.T) {
		lower := strings.ToLower(out)
		secrets := map[string]string{
			"customer name":    "budi santoso",
			"email":            "budi@example.com",
			"phone local":      "081234567890",
			"phone normalized": "6281234567890",
			"street address":   "jl. kopi no. 1",
			"tracking token":   strings.ToLower(o.TrackingToken),
			"wrong password":   "wr0ng-passw0rd-xyz",
			"admin email":      "owner@roastery.id",
			"session cookie":   strings.ToLower(f.cookie.Value),
			"csrf token":       strings.ToLower(f.csrf),
			"bank account no.": "1234567890",
			"destination area": "fake-jkt-cilandak",
		}
		for what, needle := range secrets {
			if strings.Contains(lower, needle) {
				t.Errorf("[NFR-04] the log contains the %s", what)
			}
		}
	})
}
