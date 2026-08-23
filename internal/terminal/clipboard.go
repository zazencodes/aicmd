package terminal

import (
	"errors"
	"os/exec"
	"strings"
)

// CopyToClipboard copies s using the first available clipboard tool.
func CopyToClipboard(s string) error {
	tools := []struct {
		bin  string
		args []string
	}{
		{"pbcopy", nil},  // macOS
		{"wl-copy", nil}, // Wayland
		{"xclip", []string{"-selection", "clipboard"}}, // X11
		{"xsel", []string{"--clipboard", "--input"}},   // X11
	}
	for _, t := range tools {
		path, err := exec.LookPath(t.bin)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, t.args...)
		cmd.Stdin = strings.NewReader(s)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return errors.New("no clipboard tool found (tried pbcopy, wl-copy, xclip, xsel)")
}
