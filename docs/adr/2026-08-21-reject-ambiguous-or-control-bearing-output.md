# Reject ambiguous or control-bearing provider output

Provider output is accepted only when it resolves to exactly one non-empty
line, optionally surrounded by a Markdown code fence. Output containing prose,
multiple candidate lines, invalid UTF-8, or control characters is rejected.

This keeps the review-at-the-prompt guarantee meaningful. In particular, a
carriage return or other terminal control byte must never reach terminal
injection, because it could submit or alter text before the user reviews it.
When output is ambiguous, failing visibly is safer than guessing which line is
the command.
