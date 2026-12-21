package secrets_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// NFR-04: no credential-shaped string is committed. Patterns are specific to the providers in use, so a hit is real.
var secretPatterns = map[string]*regexp.Regexp{
	"private key block":        regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`),
	"AWS access key id":        regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`),
	"Resend API key":           regexp.MustCompile(`\bre_[A-Za-z0-9]{20,}\b`),
	"Telegram bot token":       regexp.MustCompile(`\b[0-9]{8,10}:AA[A-Za-z0-9_-]{33}\b`),
	"Turnstile secret key":     regexp.MustCompile(`\b0x4AAAA[A-Za-z0-9_-]{20,}\b`),
	"password inside a DSN":    regexp.MustCompile(`postgres(ql)?://[^\s:@/]+:[^\s@/$<{]{12,}@`),
	"Biteship live key":        regexp.MustCompile(`\bbiteship_live\.[A-Za-z0-9._-]{20,}\b`),
	"Authorization bearer JWT": regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`),
}

func TestScannerRecognisesCredentialShapes(t *testing.T) {
	positive := map[string]string{
		"private key block":        "-----BEGIN RSA PRIVATE " + "KEY-----",
		"AWS access key id":        "key=AKIA" + "ABCDEFGHIJKLMNOP",
		"Resend API key":           "RESEND=re_" + strings.Repeat("a1", 12),
		"Telegram bot token":       "123456789:AA" + strings.Repeat("x", 33),
		"Turnstile secret key":     "0x4AAAA" + strings.Repeat("b", 24),
		"password inside a DSN":    "postgres://roastery:" + "Sup3rSecretPw99@db:5432/x",
		"Biteship live key":        "biteship_live." + strings.Repeat("k", 24),
		"Authorization bearer JWT": "eyJhbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3ODkwIn0." + "abcdefghijklmnop",
	}
	for name, sample := range positive {
		if !secretPatterns[name].MatchString(sample) {
			t.Errorf("[NFR-04] pattern %q does not match its sample", name)
		}
	}
	for _, benign := range []string{
		"postgres://roastery:$POSTGRES_PASSWORD@db:5432/x", "postgres://u:short@localhost/db", "RESEND_API_KEY=",
		"TURNSTILE_SECRET=dev-ok", "re_use the cache", "AKIA", "-----BEGIN CERTIFICATE-----",
	} {
		for name, re := range secretPatterns {
			if re.MatchString(benign) {
				t.Errorf("[NFR-04] pattern %q flags the placeholder %q", name, benign)
			}
		}
	}
}

func TestRepositoryHasNoCommittedSecrets(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	skipDir := map[string]bool{".git": true, "node_modules": true, ".next": true, "uploads": true, "test-results": true, "playwright-report": true, "bin": true, ".claude": true}
	scanned := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if skipDir[name] {
				return fs.SkipDir
			}
			return nil
		}
		// Real env files hold live secrets and are never opened; .env.example is the committed template.
		if name == ".env" || (strings.HasPrefix(name, ".env.") && name != ".env.example") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > 2<<20 || !info.Mode().IsRegular() {
			return nil
		}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".pdf", ".png", ".jpg", ".jpeg", ".webp", ".ico", ".woff", ".woff2", ".tsbuildinfo":
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		for what, re := range secretPatterns {
			if loc := re.FindIndex(b); loc != nil {
				rel, _ := filepath.Rel(root, path)
				line := 1 + strings.Count(string(b[:loc[0]]), "\n")
				t.Errorf("[NFR-04] %s:%d looks like a %s (value not printed)", rel, line, what)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 100 {
		t.Errorf("[NFR-04] only %d files scanned from %s; the walk is not covering the repository", scanned, root)
	}
}

func TestEnvFilesAreIgnoredByGit(t *testing.T) {
	b, err := os.ReadFile("../.gitignore")
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]bool{}
	for _, l := range strings.Split(string(b), "\n") {
		lines[strings.TrimSpace(l)] = true
	}
	if !lines[".env"] || !lines[".env.*"] {
		t.Errorf("[NFR-04] .gitignore must list .env and .env.*; has .env=%v .env.*=%v", lines[".env"], lines[".env.*"])
	}
}
