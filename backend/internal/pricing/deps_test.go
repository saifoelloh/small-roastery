package pricing

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDependencyRules(t *testing.T) {
	t.Run("[QA-05] no database or http deps", func(t *testing.T) {
		out, err := exec.Command("go", "list", "-deps", ".").Output()
		if err != nil {
			t.Fatalf("go list: %v", err)
		}
		deps := strings.Fields(string(out))
		if len(deps) == 0 {
			t.Fatal("empty dependency list")
		}
		banned := []string{"database/sql", "github.com/jackc/pgx", "net/http", "smallroastery/internal/dbgen"}
		for _, d := range deps {
			for _, b := range banned {
				if d == b || strings.HasPrefix(d, b+"/") {
					t.Errorf("forbidden dependency %s", d)
				}
			}
		}
	})
}
