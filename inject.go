//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// TIOCSTI pushes one byte into the terminal's input queue, as if typed.
// macOS: _IOW('t', 114, char) = 0x80017472; Linux: 0x5412.
func tiocstiRequest() uintptr {
	if runtime.GOOS == "darwin" {
		return 0x80017472
	}
	return 0x5412
}

// tcgetattrRequest fetches termios attributes — succeeds only on real
// terminals. macOS TIOCGETA = 0x40487413; Linux TCGETS = 0x5401.
func tcgetattrRequest() uintptr {
	if runtime.GOOS == "darwin" {
		return 0x40487413
	}
	return 0x5401
}

// isTerminal reports whether fd is a real terminal. A plain fstat is not
// enough: character devices like /dev/null would pass that check.
func isTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, tcgetattrRequest(), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

// injectIntoTerminal pushes s into the controlling terminal's input buffer.
// It returns an error when there is no controlling terminal or the ioctl
// is blocked; callers should fall back to printing.
func injectIntoTerminal(s string) error {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()

	for i := 0; i < len(s); i++ {
		c := s[i]
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), tiocstiRequest(), uintptr(unsafe.Pointer(&c)))
		if errno != 0 {
			return errno
		}
	}
	return nil
}

// copyToClipboard copies s using the first available clipboard tool.
func copyToClipboard(s string) error {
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
