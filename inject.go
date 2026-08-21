//go:build darwin || linux

package main

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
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

// tiocgpgrpRequest reads the terminal's foreground process group.
// macOS TIOCGPGRP = 0x40047477; Linux = 0x540F.
func tiocgpgrpRequest() uintptr {
	if runtime.GOOS == "darwin" {
		return 0x40047477
	}
	return 0x540F
}

// tcgetpgrp returns the foreground process group of the terminal on fd.
func tcgetpgrp(fd uintptr) (int, error) {
	var pg int
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, tiocgpgrpRequest(), uintptr(unsafe.Pointer(&pg)))
	if errno != 0 {
		return 0, errno
	}
	return pg, nil
}

// isTerminal reports whether fd is a real terminal. A plain fstat is not
// enough: character devices like /dev/null would pass that check.
func isTerminal(fd uintptr) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, tcgetattrRequest(), uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

// bgInjectArg re-execs the binary as the detached injector child.
const bgInjectArg = "__bg_inject"

// procLegacyTIOCSTI is the Linux sysctl that gates TIOCSTI. Since kernel
// 6.2 most distros ship it as 0, making the ioctl fail with EIO.
const procLegacyTIOCSTI = "/proc/sys/dev/tty/legacy_tiocsti"

// injectionBlocker returns a non-empty reason when injection is known to be
// impossible on this machine, so the parent can fall back to printing
// cleanly instead of spawning an injector doomed to fail. macOS has no
// TIOCSTI kill-switch, so only Linux can block.
func injectionBlocker() string {
	if runtime.GOOS == "linux" && legacyTIOCSTIDisabled(procLegacyTIOCSTI) {
		return "kernel has TIOCSTI disabled (dev.tty.legacy_tiocsti=0); enable with `sudo sysctl dev.tty.legacy_tiocsti=1`"
	}
	return ""
}

// legacyTIOCSTIDisabled reads the legacy_tiocsti sysctl. A missing or
// unreadable file means a pre-6.2 kernel (TIOCSTI always on) or an
// unexpected setup — either way, let the injector try.
func legacyTIOCSTIDisabled(path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(b)) == "0"
}

// scheduleInjection spawns a detached copy of aicmd that injects the command
// once the shell's line editor is active. Injection must not happen while
// the shell is still waiting for us: bytes queued before ZLE/readline starts
// are treated as typeahead, which prompt frameworks redraw above the prompt
// (and canonical-mode ECHO would show them outright). The shell only resumes
// once we exit, so the actual injection has to happen after that — hence a
// detached child that outlives us (see runBGInject for how it regains
// TIOCSTI rights).
func scheduleInjection(command string) error {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return err
	}
	f.Close()

	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, bgInjectArg)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	// The command travels via stdin, not argv, so it isn't exposed in ps.
	io.WriteString(stdin, command)
	stdin.Close()
	debugf("bg injector spawned pid=%d", cmd.Process.Pid)
	return cmd.Process.Release()
}

// runBGInject is the detached child: wait for the line editor, then inject.
// The editor (ZLE, readline) puts the terminal in raw mode — ICANON off —
// which is both the signal that it is ready and the guarantee that the
// kernel won't echo the injected bytes (the editor displays them itself).
func runBGInject() error {
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	command := string(b)
	debugf("bg child: read %d bytes from stdin", len(command))

	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		debugf("bg child: open /dev/tty: %v", err)
		return err
	}
	defer f.Close()
	fd := f.Fd()

	deadline := time.Now().Add(2 * time.Second)
	polls := 0
	for {
		polls++
		var t syscall.Termios
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, tcgetattrRequest(), uintptr(unsafe.Pointer(&t)))
		if errno == 0 && t.Lflag&syscall.ICANON == 0 {
			debugf("bg child: line editor active after %d polls (lflag=%#x)", polls, t.Lflag)
			break
		}
		if time.Now().After(deadline) {
			debugf("bg child: timeout after %d polls (errno=%v)", polls, errno)
			// No line editor showed up — print the command so it isn't lost.
			io.WriteString(f, command+"\n")
			return errors.New("timed out waiting for the line editor; printed instead")
		}
		time.Sleep(15 * time.Millisecond)
	}

	// macOS only honors TIOCSTI from the terminal's foreground process
	// group. Ours died with the parent (the shell reclaimed foreground when
	// we exited), so join whatever group is foreground now — the shell's.
	// Same-session setpgid is legal and invisible to the shell's job table.
	if pg, err := tcgetpgrp(fd); err == nil {
		if err := syscall.Setpgid(0, pg); err != nil {
			debugf("bg child: setpgid to foreground pgrp %d: %v", pg, err)
		}
	} else {
		debugf("bg child: tcgetpgrp: %v", err)
	}

	for i := 0; i < len(command); i++ {
		c := command[i]
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, tiocstiRequest(), uintptr(unsafe.Pointer(&c)))
		if errno != 0 {
			debugf("bg child: TIOCSTI byte %d: %v", i, errno)
			// A failed byte can leave a command prefix in the editor. Ask the
			// editor to clear its buffer; if TIOCSTI itself is unavailable, print
			// a conspicuous warning so the fragment cannot be mistaken for the
			// complete reviewed command.
			clear := byte(0x15) // Ctrl-U in readline and ZLE's default keymaps.
			syscall.Syscall(syscall.SYS_IOCTL, fd, tiocstiRequest(), uintptr(unsafe.Pointer(&clear)))
			io.WriteString(f, "\r\naicmd: injection failed; discard any partial command at the prompt\r\n")
			return errno
		}
	}
	debugf("bg child: injected %d bytes", len(command))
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
