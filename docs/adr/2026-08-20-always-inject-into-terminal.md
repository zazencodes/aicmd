# Always inject into the terminal input buffer

2026-08-20

Injection is the defining behaviour of `aicmd`, not an option: there is no
`--no-inject` flag and there shouldn't be one. When stdout is piped or
redirected we print instead (automatic, not configurable), and when injection
is impossible (no controlling terminal, `TIOCSTI` blocked) we print with a
one-line notice — degrading to print beats failing. TTY detection uses the
`TIOCGETA`/`TCGETS` ioctl, not fstat's character-device bit, which `/dev/null`
also satisfies.

The same "one obvious behaviour" principle is why `--no-clipboard` and `-p`
were removed at the same time: clipboard is an on/off config key (default
off), and provider is folded into the `provider/model/thinking` spec string.
If non-injecting interactive runs are ever needed, bring that back as a
config key (`inject = false`), not a CLI flag.

Delivery is deferred on purpose: aicmd re-execs a detached copy of itself
that waits for the line editor to enter raw mode and only then injects.
Bytes sitting in the queue when ZLE/readline starts get treated as typeahead
— prompt frameworks (p10k) redraw those above the prompt, and canonical-mode
ECHO would show them outright; arriving after the editor is up avoids both.
Two platform constraints shape the helper: the shell only resumes after aicmd
exits (so the injector must outlive it), and macOS honors `TIOCSTI` only
from the terminal's foreground process group (so the helper joins the
shell's group via `tcgetpgrp`/`setpgid` before injecting). Do not "simplify"
this back to synchronous injection — the artifact returns.
