package terminal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyTIOCSTIDisabled(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-file")
	if legacyTIOCSTIDisabled(missing) {
		t.Error("missing sysctl file (pre-6.2 kernel) should not block injection")
	}

	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"disabled", "0\n", true},
		{"disabled no newline", "0", true},
		{"enabled", "1\n", false},
		{"garbage", "not-a-number\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "legacy_tiocsti")
			if err := os.WriteFile(p, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := legacyTIOCSTIDisabled(p); got != tc.want {
				t.Errorf("legacyTIOCSTIDisabled(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}
