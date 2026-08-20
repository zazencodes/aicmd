# Never execute the generated command

2026-08-20

`aicmd` never runs the command it generates. It injects the command into the
terminal's input buffer so it sits at the user's prompt, and exits. The user
reviews it and presses Enter themselves — that review step is the product.
This keeps the tool safe by construction (no surprise execution, no shell
quoting escapes, no privilege questions) and keeps it simple: no process
spawning, no output handling, no interactivity. Any future feature that runs
the command for the user (auto-Enter, `--yes` mode) contradicts this ADR and
needs its own record here first.
