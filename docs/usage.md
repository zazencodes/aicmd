# Usage guide

`aicmd` turns a natural-language request into one shell command and places
that command at your terminal prompt. It does not execute the command; review
or edit it, then press Enter yourself.

## Supplying a prompt

Pass a request as command-line words:

```sh
aicmd find large files changed this week
```

With no command-line words, `aicmd` reads the request from standard input:

```sh
printf '%s\n' 'show the five largest directories here' | aicmd
```

Running `aicmd` with no arguments in an interactive terminal prints help.
An empty piped request is an error.

## Flags

| Flag | Meaning |
| --- | --- |
| `-m <spec>`, `--model <spec>` | Override the configured `provider/model/effort` for this run |
| `-x`, `--verbose` | Write effective configuration, the provider prompt, and available model progress or reasoning to stderr |
| `-v`, `--version` | Print the version |
| `-h`, `--help` | Print help |

Flags can appear before or after prompt words:

```sh
aicmd --verbose list hidden files
aicmd list hidden files --verbose
```

Use one dash for one-letter flags and two for long flags. To include text that
looks like a recognized flag in the request, put it after `--`:

```sh
aicmd explain how to pass -- --verbose to another command
```

See the [configuration guide](configuration.md) for model specs and defaults.

## What happens to the generated command

When stdout is an interactive terminal, `aicmd` schedules a detached helper
that waits for the shell's line editor, then inserts the command into its input
buffer. The command may appear a fraction of a second after the prompt returns.
Waiting avoids prompt frameworks and line editors redrawing or mangling input
that arrived too early.

If stdout is redirected, injection is disabled and the command is printed as
a single line. This makes composition predictable:

```sh
aicmd print the current git branch > command.txt
```

If interactive injection is unavailable—for example, there is no controlling
terminal or Linux has disabled `TIOCSTI`—`aicmd` prints a notice to stderr and
the command to stdout. Platform-specific details and the Linux setting are in
[Platform support](portability.md).

Clipboard copying, when configured, happens whether the command was injected
or printed. A clipboard failure is reported but does not discard the command.

## Safety and output validation

Generated commands are untrusted input. `aicmd` asks the provider for exactly
one command line, cleans minor wrappers such as a Markdown fence or leading
shell prompt, and rejects:

- empty responses;
- multiple non-empty lines or ambiguous Markdown;
- invalid UTF-8; and
- terminal control characters.

Accepted output still requires your judgment. `aicmd` deliberately has no path
that executes it automatically.

CLI providers receive the full request through stdin rather than as a
command-line argument, keeping it out of ordinary process listings. API
providers send it in the encrypted HTTPS request body; it never appears in
`aicmd`'s argv. CLI providers run in non-interactive or print mode. Codex is
also run read-only and without repository requirements or persistent session
state.

## Providers and errors

CLI providers use their existing authenticated sessions. In particular, the
Claude child process does not inherit `ANTHROPIC_API_KEY`, so it uses Claude
Code's own login rather than silently switching billing identities. API
providers instead read the environment variables documented in the
[configuration guide](configuration.md); keys are never CLI arguments or
config values.

Provider authentication, quota, model, and process errors are returned to
stderr. Authentication-looking failures include a provider-specific login
hint. Each request has a 90-second timeout.

Use verbose mode to inspect the effective model and clipboard configuration,
the constructed model prompt, and whatever progress or reasoning the provider
exposes:

```sh
aicmd -x summarize disk usage as one command
```

Verbose diagnostics go to stderr, so stdout remains usable when redirected.
The amount of detail differs by provider.

Provider executables are resolved through `PATH`. Select the provider with the
model spec.
