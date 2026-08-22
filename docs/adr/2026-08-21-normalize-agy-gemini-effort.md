# Normalize agy Gemini effort

2026-08-21

The public model spec consistently uses `provider/model/effort`, replacing
the earlier `thinking` name for its third component. Although
agy's Gemini catalog encodes effort in both the model ID and a separate
`--effort` flag, users name the unsuffixed model (for example,
`agy/gemini-3.7-flash/high`). The agy adapter appends the selected effort to
the Gemini model ID before invoking the provider.

This provider-specific translation keeps upstream duplication out of aicmd's
configuration format. It applies only to Gemini IDs; other agy model names are
passed through unchanged.
