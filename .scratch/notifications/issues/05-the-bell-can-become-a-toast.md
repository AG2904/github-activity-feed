# 05: The bell can become a toast

**What to build:** document the second notification path Windows Terminal 1.26
added, and stop the capability table from implying that a stock Windows Terminal
cannot notify at all. Since 1.26, `bellStyle: "notification"` turns the terminal
bell into a real system toast: it needs no `compatibility.allowOSC777`, it is off
by default, and it carries no event text because the bell is a single byte. That
makes `--notify bell` a first-class notification on Windows Terminal, not just an
audible fallback, and it is the only toast a stock-terminal user gets without
configuration beyond that one setting.

**Why:** the 1.26 release notes pair the two features — "support applications
emitting a notification with OSC 777 … and additionally support for displaying a
notification when a bell is triggered. Please note that both of these behaviors are
off by default", with `compatibility.allowOSC777` and `bellStyle: notification`
([v1.26.2734.0 notes](https://github.com/microsoft/terminal/discussions/20759)).
The current table only names `all`/`audible`/`window`/`taskbar`, so a reader on a
stock 1.26 concludes `osc` is silent and misses that `bell` can show a toast. The
1.26 implementation also suppresses the notification while the window is already
focused (PR #20012); confirm that in the by-hand pass before stating it as fact.

**Blocked by:** None

**Status:** ready-for-human

Implementado en `66e3bc3`: la tabla separa las dos vías y documenta sus ajustes. Queda
el chequeo visual del toast en una Windows Terminal 1.26 real, con la versión usada.

- [x] `docs/cli-testing.md` names the two independent Windows Terminal paths and
      their exact settings: `OSC 777` needs 1.26+ **and**
      `profiles.defaults."compatibility.allowOSC777": true`; the bell-to-toast
      path needs 1.26+ **and** `profiles.defaults."bellStyle": "notification"`,
      with no `allowOSC777`.
- [x] Both are documented as **off by default**, and the table says that on
      Windows Terminal older than 1.26 neither exists: `osc`/`auto` are silent and
      `bell` is the only signal.
- [x] The bell path is documented as carrying **no event text** by construction,
      so it cannot be injected.
- [x] The bell-style section shows the exact JSON for `notification` alongside the
      existing `all`/`audible`/`window`/`taskbar` values.
- [ ] The by-hand check testifies the result with the terminal and version used.
- [x] `docs/cli-flow.md` gains at most one clause: the capability table stays in
      `docs/cli-testing.md`.
- [x] No behaviour, flag or output contract changes; no code is touched.
- [x] The 1.26 release notes are cited where the two paths are described.
