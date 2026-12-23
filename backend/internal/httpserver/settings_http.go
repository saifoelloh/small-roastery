package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"smallroastery/internal/api"
	"smallroastery/internal/auth"
	"smallroastery/internal/settings"
)

// convert copies src into a T through JSON; settings and the generated API types share field names.
func convert[T any](src any) (T, error) {
	var out T
	b, err := json.Marshal(src)
	if err != nil {
		return out, fmt.Errorf("encode %T: %w", src, err)
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("decode %T: %w", out, err)
	}
	return out, nil
}

func settingsErr(err error) error {
	if errors.Is(err, settings.ErrInvalid) {
		return &apiError{http.StatusBadRequest, "validation", strings.TrimPrefix(err.Error(), settings.ErrInvalid.Error()+": ")}
	}
	return err
}

// precheckSettingsBody rejects unknown keys, nulls and missing nested members before the generated
// decoder (which would silently drop or zero them) sees the body.
func precheckSettingsBody(w http.ResponseWriter, r *http.Request) bool {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "request body could not be read")
		return false
	}
	if _, err := settings.ParsePatch(b); err != nil {
		writeError(w, http.StatusBadRequest, "validation", strings.TrimPrefix(err.Error(), settings.ErrInvalid.Error()+": "))
		return false
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	return true
}

func (s *server) AdminGetSettings(ctx context.Context, _ api.AdminGetSettingsRequestObject) (api.AdminGetSettingsResponseObject, error) {
	if s.deps.Settings == nil {
		return nil, errNotImplemented
	}
	snap, err := s.deps.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	out, err := convert[api.Settings](snap)
	if err != nil {
		return nil, err
	}
	return api.AdminGetSettings200JSONResponse(out), nil
}

func (s *server) AdminUpdateSettings(ctx context.Context, req api.AdminUpdateSettingsRequestObject) (api.AdminUpdateSettingsResponseObject, error) {
	if s.deps.Settings == nil {
		return nil, errNotImplemented
	}
	if req.Body == nil {
		return nil, &apiError{http.StatusBadRequest, "validation", "body is required"}
	}
	b, err := json.Marshal(req.Body)
	if err != nil {
		return nil, fmt.Errorf("encode settings update: %w", err)
	}
	patch, err := settings.ParsePatch(b)
	if err != nil {
		return nil, settingsErr(err)
	}
	sess := ctx.Value(ctxSession).(auth.Session)
	snap, err := s.deps.Settings.Update(ctx, sess.Email, patch)
	if err != nil {
		return nil, settingsErr(err)
	}
	out, err := convert[api.Settings](snap)
	if err != nil {
		return nil, err
	}
	return api.AdminUpdateSettings200JSONResponse(out), nil
}

var dayNames = [...]string{"", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}

// dayList renders ISO weekdays, folding runs of three or more into a range ("Mon–Sat").
func dayList(iso []int) string {
	ds := slices.Sorted(slices.Values(iso))
	var parts []string
	for i := 0; i < len(ds); {
		j := i
		for j+1 < len(ds) && ds[j+1] == ds[j]+1 {
			j++
		}
		switch {
		case j-i >= 2:
			parts = append(parts, dayNames[ds[i]]+"–"+dayNames[ds[j]])
		default:
			for k := i; k <= j; k++ {
				parts = append(parts, dayNames[ds[k]])
			}
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

func (s *server) GetStore(ctx context.Context, _ api.GetStoreRequestObject) (api.GetStoreResponseObject, error) {
	if s.deps.Settings == nil {
		return nil, errNotImplemented
	}
	snap, err := s.deps.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	full := false
	if s.deps.DailyCapFull != nil {
		if full, err = s.deps.DailyCapFull(ctx); err != nil {
			return nil, fmt.Errorf("daily cap: %w", err)
		}
	}
	sp := snap.ShippingPromise
	// Built explicitly (not by converting the snapshot) so a new setting can never leak by default.
	out, err := convert[api.PublicStore](map[string]any{
		"store_open":        snap.StoreOpen,
		"daily_cap_full":    full,
		"announcement":      snap.Announcement,
		"announcement_en":   snap.AnnouncementEN,
		"whatsapp_number":   snap.WhatsappNumber,
		"pirt_number":       snap.PirtNumber,
		"packaging_tare_g":  snap.PackagingTareG,
		"unique_code_range": map[string]any{"min": snap.UniqueCodeRange.Min, "max": snap.UniqueCodeRange.Max},
		"shipping_promise": map[string]any{
			"instant": map[string]any{
				"window_start": sp.Instant.WindowStart, "window_end": sp.Instant.WindowEnd, "ship_days": sp.Instant.ShipDays,
				"text": fmt.Sprintf("Instant couriers ship %s, %s–%s: paid by %s ships the same day; later orders ship the next ship day.", dayList(sp.Instant.ShipDays), sp.Instant.WindowStart, sp.Instant.WindowEnd, sp.Instant.WindowEnd),
			},
			"regular": map[string]any{
				"cutoff": sp.Regular.Cutoff, "ship_days": sp.Regular.ShipDays,
				"text": fmt.Sprintf("Regular couriers ship %s: paid by %s ships the same day; later orders ship the next ship day.", dayList(sp.Regular.ShipDays), sp.Regular.Cutoff),
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return api.GetStore200JSONResponse(out), nil
}
