# Platform support notes

Research from 2026-08-20 on where `aicmd`'s terminal injection works, and
what supporting each platform takes. Current state: **macOS fully working,
Linux works with a caveat, Windows unsupported.**

Background on the mechanism (details in
[adr/2026-08-20-always-inject-into-terminal.md](adr/2026-08-20-always-inject-into-terminal.md)):
a detached re-exec of `aicmd` waits for the shell's line editor to put the
tty in raw mode, joins the tty's foreground process group, then pushes the
command into the input queue with the `TIOCSTI` ioctl.

## macOS — working

Everything the design relies on is stable XNU kernel ABI, identical on
Intel and Apple Silicon: the ioctl constants (`TIOCSTI` 0x80017472,
`TIOCGETA`, `TIOCGPGRP`), the rule that `TIOCSTI` is only honored from the
tty's foreground process group, and same-session `setpgid`. Verified on
macOS 26 (darwin/arm64) with zsh + p10k + zsh-syntax-highlighting, both on a
bare terminal and inside tmux.

Terminal emulators don't matter: echo and injection happen in the kernel's
pty layer, so Ghostty/iTerm2/Terminal.app/VS Code/tmux all behave the same.
Any shell with a raw-mode line editor (zsh, bash, fish) works; a shell
without one hits the injector's 2s timeout and gets the command printed to
the terminal instead — degraded, not broken. macOS has no kill-switch for
`TIOCSTI`.

## Linux — works where TIOCSTI is enabled (often not, by default)

All constants and process-group mechanics used are correct on Linux
(`TIOCSTI` 0x5412, `TCGETS` 0x5401, `TIOCGPGRP` 0x540F, same `setpgid`
rules), and the build targets compile.

The caveat: since kernel 6.2 (2023), most distros ship
`dev.tty.legacy_tiocsti=0`, which disables `TIOCSTI` entirely — the ioctl
fails with `EIO`. This is the default on Debian 12, Ubuntu 23.04+, Fedora
38+, etc. On those machines the injector's current fallback is printing the
command to `/dev/tty` while the line editor is active — the command isn't
lost, but it's messy.

Before calling Linux supported:

- Check `/proc/sys/dev/tty/legacy_tiocsti` at runtime; when it's `0`, take
  the clean print fallback in the parent (with a one-line notice) instead of
  spawning the injector. ~20 lines, stdlib only.
- Document `sudo sysctl dev.tty.legacy_tiocsti=1` for users who want
  injection on Linux.
- Test matrix to run on a real Linux box: bash + zsh, X11 (xclip/xsel) and
  Wayland (wl-copy) clipboard paths, tmux, and both sysctl values.

## Windows — unsupported by design (for now)

`inject.go` is gated behind `//go:build darwin || linux` and nothing
provides the injection functions on Windows, so the package doesn't compile
for `GOOS=windows`. There is no `TIOCSTI` on Windows; the equivalent is
`WriteConsoleInput` (or `SendInput`), a different API with its own rules —
e.g. it only works on the console attached to the calling process, and
Windows Terminal / ConPTY behave differently from legacy conhost.

Supporting it means: an `inject_windows.go` implementing deferred injection
over `WriteConsoleInput`, deciding the "is a line editor active" equivalent
(there's no termios to poll — likely just a short fixed delay), a clipboard
path via `clip.exe`, and adding `windows/amd64` to the release matrix and
installer. Until then, the honest failure mode is "doesn't build", and the
release pipeline simply doesn't ship Windows binaries.
