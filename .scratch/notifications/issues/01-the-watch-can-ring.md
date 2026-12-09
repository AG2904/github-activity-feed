# 01: The watch can ring

**What to build:** a developer running `feed watch` can get a signal outside the
feed and get one. The `watch` command gains a `--notify` flag that takes `off`,
`bell`, `osc` and `auto`; `bell` is the default, `off` silences it, and this
ticket makes `bell` real while `osc` and `auto` are accepted and behave as `off`
until their own ticket lands. One bell is written per event the feed shows, and nothing at all
is written for the backfill, for `feed history`, or for an event the local filter
discards. The signal goes to the console the process is attached to, never to
stdout or stderr, and with no console attached the whole thing is a no-op. No
process is spawned and no dependency is added.

**Blocked by:** None (can start immediately)

**Status:** ready-for-human

Verificación manual: el chequeo audible del bell quedó cerrado por el dueño el 5
de diciembre de 2026; lo que sigue abierto son los frames visuales de los tickets
03 y 04. Comandos y entorno en
[`docs/cli-testing.md`](../../../docs/cli-testing.md) (Paso 13), y la observación
manual completa en
[`docs/tickets/notifications/01-the-watch-can-ring.md`](../../../docs/tickets/notifications/01-the-watch-can-ring.md).

- [x] `feed watch` without a flag rings once per shown live event, and
      `--notify=off` rings for none: the bell is audible — confirmed by the owner
      on a Windows console on 2026-12-05 — and the default is pinned by
      `TestWatchNotifyStartsAsABell`.
- [x] An unknown `--notify` value exits `2` and prints the usage line naming the
      four accepted values; `feed watch --help` shows the same four.
- [x] Nothing new reaches stdout or stderr in any mode: a redirected watch is
      byte-identical to the base commit for the same scripted relay, and `--json`
      output is unchanged.
- [x] Backfill and `feed history` never ring, even with a mode enabled.
- [x] A filtered event is not signalled, because the rule is "shown", not
      "received"; the by-hand case is recorded in the manual testing document.
- [x] With no console attached (the suite's pipes, a service, a redirected
      shell), the mode is a no-op and every exit code is unchanged.
- [x] A signal that cannot be delivered never surfaces as an error, is not
      retried, and does not change the `stopped · …` session account.
- [x] The client still exits `0` on `Ctrl-C` with a mode enabled.
- [x] The client's flow document describes the sink as part of the output policy
      and states explicitly that it is not output, with the "shown, not received"
      rule; the manual testing document gains the by-hand bell check.
- [x] The shipped client still imports no process-spawning package.

## Comments

- 2026-11-21 — golangci-lint v2.15.0 (la versión que corre CI) sobre `client/`:
  **0 issues**. En el primer intento marcó dos parámetros sin usar en
  `internal/notify/notify_test.go` (`revive unused-parameter`), arreglados en el
  código, no con `//nolint`. `go test -race` no corre en esta máquina (sin
  cgo/gcc); lo cubre CI. Queda pendiente solo la campanada audible y los casos
  B/C.
- 2026-12-09 — la campanada audible y los casos B/C (backfill, evento filtrado y
  `history`) se observaron a mano y quedaron registrados en
  `docs/tickets/notifications/01-the-watch-can-ring.md` ("Chequeo a mano —
  observación del dueño"). El documento de trabajo `manual-verification.md` se
  borró: sus dos chequeos ya están registrados.
