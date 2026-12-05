# 06: tmux passthrough is `on` for a visible pane

**What to build:** correct the tmux claim in the manual testing document and in
ADR-0017. Both say the escape only passes with `allow-passthrough all`, and that
`all` is what "turns the filtering off for every pane". The tmux option table says
otherwise: `on` passes passthrough for **visible** panes, and `all` additionally
allows **invisible** ones. The client still does not wrap the frame and still does
not touch the setting; only the explanation of what the user would have to do
changes.

**Why:** `allow-passthrough` was added with two levels precisely so a user can
enable it for the pane they are looking at without covering the hidden ones
([tmux options table](https://raw.githubusercontent.com/tmux/tmux/master/options-table.c)).
Telling a reader that `all` is required makes the setting sound broader and more
dangerous than it is, and hides the smaller option they probably want.

**Blocked by:** None

**Status:** ready-for-human

Implementado en el ADR y en `docs/cli-testing.md`: `on` para el panel visible, `all`
suma los invisibles. Sin chequeo manual pendiente; espera revisión y merge.

- [x] `docs/cli-testing.md` states the difference: `on` for a visible pane, `all`
      when invisible panes must pass it too.
- [x] The document keeps the decision: the client does not wrap the frame in a
      multiplexer escape and does not change the user's tmux configuration; the
      recommendation stays "use `--notify bell` or enable it yourself".
- [x] ADR-0017's rejected-option paragraph is corrected the same way, without
      changing the option that was rejected or the decision it records.
- [x] The tmux source is cited where the two levels are described.
- [x] No behaviour, flag or output contract changes; no code is touched.
