# Ticket 04 - Auto and the capability map

## Resumen

`--notify=auto` deja de obligar al lector a saber qué terminal tiene: el modo elige
el frame cuando el entorno ya publica la identidad de una terminal que entiende una
secuencia de notificación, y el bell cuando no la publica. La elección es una
función pura de un `Lookup` inyectado —el entorno, leído una sola vez al construir
el sink—, así que no consulta la terminal, no escribe un byte para averiguarlo y
ningún test depende de la máquina donde corre. El ticket también publica el mapa de
capacidades con el que se verifica la función a mano: qué terminal actúa sobre qué
secuencia y desde qué versión, cuáles caen al bell, cómo hacer visible el bell en
Windows Terminal, qué necesita tmux y por qué el cliente no lo configura, y la
afirmación explícita de que ninguno de esos ajustes lo toca el cliente.

El trabajo entró con la cadena de notificaciones, mergeada en `main` con los PRs
#45–#53 (`main` en `b70a524`); esta porción es la que resuelve `auto` y entrega el
mapa.

**Discrepancia de forma, registrada y no corregida acá.** El criterio del ticket dice
que la tabla por terminal vive en el documento de pruebas manuales, y el documento de
pruebas manuales del cliente es `docs/cli-testing.md`. La tabla quedó ahí, en
`docs/cli-testing.md:445-456` con su prosa en `docs/cli-testing.md:435-486`, y **no**
en `docs/manual-testing.md`, que es el recorrido del relay y no menciona la
notificación ni una vez. El propio cuerpo del ticket ya apuntaba a `docs/cli-testing.md`
("paso 13"), y los tickets 05 y 06 nombran ese mismo archivo; la letra del criterio
es la que quedó desalineada. Se detalla en AC3.

## Cambios Realizados

### `client/internal/notify/frame.go` — la detección, sin consulta

- `Detect(lookup Lookup) Protocol` traduce el entorno publicado a un protocolo, en
  ese orden: `KITTY_WINDOW_ID` no vacío o `TERM=xterm-kitty` → `OSC99`;
  `WT_SESSION` no vacío → `OSC777`; `TERM_PROGRAM` en `iTerm.app`, `ghostty` o
  `WezTerm` → `OSC9`; `TERM=xterm-ghostty` → `OSC9`; cualquier otra cosa →
  `NoProtocol`.
- La firma es el argumento del ticket: la única entrada es `Lookup` y la función no
  tiene escritor, así que un sondeo no es representable en este código. El
  comentario de `Detect` deja escrita la razón —una consulta escribe la respuesta de
  la terminal en un scrollback que la sesión no puede limpiar, y una terminal que no
  implementa la consulta imprime los bytes literalmente— (ADR-0017).
- `Protocol` con sus cuatro valores (`NoProtocol`, `OSC9`, `OSC777`, `OSC99`) es la
  tabla que `auto` y `osc` comparten; `NoProtocol` no significa "sin señal", sino
  "el entorno no identificó la terminal".

### `client/internal/notify/notify.go` — `auto` como resolución, no como modo de escritura

- `resolve(mode, lookup)` es la decisión completa: `Auto` devuelve
  `(OSC, Detect(lookup))` cuando la detección contesta y `(Bell, NoProtocol)` cuando
  no; `OSC` conserva el `NoProtocol` detectado —el frame cae entonces a `OSC 9`, la
  secuencia más extendida—; `Bell` y `Off` nunca miran el entorno.
- `New(mode, out, escapes, lookup)` resuelve `auto` al construir el sink, de modo que
  el `Sink` guarda siempre una señal concreta y `Notify` no vuelve a decidir. Es
  además el único punto donde la capacidad de la consola entra en la cuenta: si la
  consola no acepta secuencias (`escapes == false`), `auto` cae al bell —una señal
  entregable es mejor que una que se imprimiría literal—, mientras que un `osc`
  explícito, que pidió un frame, no escribe nada. `Off` anula el escritor.
- `Notify(event)` es el único lugar que escribe: `\a` para `Bell`, `Frame(protocol,
  event)` para `OSC`, y todo fallo de escritura se descarta. Sin escritor —modo `off`,
  o proceso sin consola— es un no-op.

### `client/internal/cli/` — el flag y su lugar en la sesión

- `cli.go:115-128`: `defaultNotify = "bell"` y `addNotifyFlag(fs)` registrando
  `--notify` con el texto de `notify.Values()`. La función existe separada para que
  el default se pueda pinear: el bell va al dispositivo de consola y ningún pipe
  puede observar en qué modo terminó un watch que no nombró el flag.
- `cli.go:66` y `watch.go:28`: la línea de uso nombra los cuatro modos con
  `notify.Syntax()` (`--notify <off|bell|osc|auto>`) y dice en qué modo arranca.
- `watch.go:34-45`: el valor se parsea con `notify.Parse`; un valor desconocido es
  error de uso (`2`) con el mensaje `feed watch: --notify "x" is not one of off,
  bell, osc or auto` más el uso, sin tocar la red.
- `watch.go:64-73`: la consola se abre solo si el modo no es `off` y el sink se
  construye con `notify.New(mode, device, escapes, os.Getenv)`. `os.Getenv` es el
  `Lookup` de producción; el entorno se lee en el borde de la sesión, una vez.
- `watch.go:195-209`: `signal.Notify(event)` va después de que la tarjeta se
  escribió y solo para un evento mostrado del vivo; backfill e historial comparten
  `paint` y no rinden.

### `docs/cli-flow.md` — el flag y `auto` donde se documenta el watch

- `docs/cli-flow.md:35` suma `--notify <off|bell|osc|auto>` a la lista de flags de
  `watch` en el diagrama, y `docs/cli-flow.md:66-67` ubica `notify.Sink.Notify` justo
  después de la escritura del evento.
- `docs/cli-flow.md:115-124` (paso 7) presenta la señal como la segunda decisión de
  salida, con los cuatro modos, el default `bell` y la regla "mostrado, no recibido".
- `docs/cli-flow.md:125-142` (paso 8) describe la detección por entorno, el frame y el
  desvío de `auto` —"no inventa un protocolo"—, y remite la tabla a
  `docs/cli-testing.md` en lugar de reproducirla: `docs/cli-flow.md:139-142`. El mapa
  no gana la tabla de capacidades.
- `docs/cli-flow.md:344-352` deja el invariante: la notificación no es salida, `bell`
  es el default, `off` es cómo se silencia y una señal que no se puede entregar se
  descarta (ADR-0017).

### `docs/cli-testing.md` — el mapa de capacidades y el paso a mano

- `docs/cli-testing.md:379-433` (paso 13) cubre los cuatro valores, el default, la
  comparación `bell` contra `off` sobre `out.txt`/`err.txt`, la tabla de casos por
  situación y el párrafo de `osc`/`auto` sin consulta. La nota de
  `docs/cli-testing.md:431-433` declara pendiente el chequeo visual —qué terminal y
  qué versión—; la forma del frame la fijan los unitarios de `internal/notify`.
- `docs/cli-testing.md:435-456`: los dos caminos independientes de Windows Terminal
  1.26 —`OSC 777` con `compatibility.allowOSC777` y el bell convertido en toast con
  `bellStyle: "notification"`—, la fila de la versión anterior a 1.26, y las filas de
  Ghostty, iTerm2, WezTerm y kitty (`OSC 9`, `OSC 99`) frente a GNOME Terminal,
  Alacritty y Terminal.app, que caen al bell.
- `docs/cli-testing.md:458-476`: el paso de habilitación en Windows Terminal con los
  valores de `bellStyle` (`audible`, `window`, `taskbar`, `all`, `none`, más
  `notification` desde la 1.26), el ejemplo de `settings.json`, la advertencia de que
  `none` es el falso negativo número uno y el equivalente en VS Code.
- `docs/cli-testing.md:478-486`: el párrafo de tmux —la secuencia no pasa por
  defecto, `allow-passthrough on` la deja pasar en el panel visible, `all` suma los
  invisibles, el cliente no envuelve el frame ni toca la configuración del usuario— y
  la frase que cierra el criterio: ninguno de esos ajustes lo toca el cliente.
- `docs/cli-testing.md:507-510` (matriz de casos) marca el flag y la invariante de
  flujos como automatizados, el bell como verificación a mano y `osc`/`auto` como
  parcial: la forma y la elección en `internal/notify`, el efecto visual a mano.

### Tests que sostienen la porción

- `client/internal/notify/frame_test.go:19`
  `TestDetectReadsOnlyWhatTheTerminalPublishes` — siete casos de entorno, incluido
  el que no identifica nada y devuelve `NoProtocol`. Es la prueba estructural de que
  `auto` no sondea: la única entrada de `Detect` es el `Lookup`, y no hay escritor en
  juego.
- `client/internal/notify/notify_test.go:19`
  `TestResolveTurnsAutoIntoWhatTheTerminalCanDo` — seis casos que fijan `auto` sobre
  kitty (`OSC`/`OSC99`), `auto` sobre un entorno vacío (`Bell`/`NoProtocol`) y que
  `bell` y `off` no detectan.
- `client/internal/notify/notify_test.go:51` `TestSinkWritesTheResolvedSignal` — los
  subcasos `osc writes the kitty frame` y `auto writes the frame the terminal speaks`
  esperan **la misma** cadena,
  `\x1b]99;;maria.perez merged fix/memory-leak into main`, y `auto falls back to the
  bell` espera exactamente `\a`: en una terminal identificada `auto` escribe lo mismo
  que `osc`, y sin identificación escribe lo mismo que `bell`.
- `client/internal/notify/notify_test.go:100`
  `TestSinkNeverWritesAFrameWhereEscapesAreNotUnderstood` — con `escapes == false`,
  `osc` no escribe nada y `auto` cae al bell.
- `client/internal/cli/notify_flag_test.go:15` `TestWatchNotifyStartsAsABell` — el
  `DefValue` que registra `addNotifyFlag` es `bell` y parsea como `notify.Bell`.
- `client/test/notify_test.go:12`, `:36`, `:51` — el rechazo con `2` y los cuatro
  valores nombrados, la aceptación de los cuatro y el uso con
  `--notify <off|bell|osc|auto>` más `--notify starts in bell`.
- `client/test/notify_test.go:72` `TestWatchNotificationsLeaveTheStreamsAlone` — para
  `off`, `bell`, `osc` y `auto`, la tarjeta es idéntica a la de la corrida sin flag y
  ninguna de las dos corrientes lleva un `\a` ni un `\x1b`.

## Comportamiento resultante

Sin flag, un `watch` arranca en `bell` y suena una vez por tarjeta mostrada del vivo.
Lo que decide `auto`, con el entorno como única entrada:

| Modo | Entorno | Qué escribe en la consola |
| --- | --- | --- |
| `auto` | `KITTY_WINDOW_ID` o `TERM=xterm-kitty` | el frame `OSC 99`, idéntico byte a byte al de `osc` |
| `auto` | `WT_SESSION` | el frame `OSC 777;notify` |
| `auto` | `TERM_PROGRAM` en `iTerm.app`, `ghostty`, `WezTerm`, o `TERM=xterm-ghostty` | el frame `OSC 9` |
| `auto` | nada de lo anterior, o sin consola | un solo `\a` |
| `auto` | consola que rechaza secuencias VT | un solo `\a` |
| `osc` | entorno identificado | el frame del protocolo detectado |
| `osc` | entorno sin identificar | el frame `OSC 9`, la secuencia más extendida |
| `osc` | consola que rechaza secuencias VT | nada |
| `bell` | cualquiera | un solo `\a` |
| `off` | cualquiera | nada, y la consola no se abre |

Lo que no cambia en ningún caso: stdout sigue llevando solo eventos y stderr solo
texto plano, así que las dos corrientes son byte por byte iguales a las de la misma
corrida con `--notify=off`. Tampoco cambia el backfill ni `feed history`, que
comparten el escritor de tarjetas y no rinden, ni un evento que el filtro descartó.
Un valor desconocido es error de uso (`2`) con el uso y los cuatro valores aceptados.
Ninguna señal altera un código de salida.

## Verificación

Evidencia observada sobre el árbol que quedó en `main`, recogida por el orquestador:

```text
gofmt -l .                     sin salida
go vet ./...                   sin salida
go test -count=1 ./...         exit 0
  ok  .../client/internal/activity  2.268s
  ok  .../client/internal/cli       1.308s
  ok  .../client/internal/notify    1.198s
  ok  .../client/internal/render    0.801s
  ok  .../client/internal/sse       1.398s
  ok  .../client/test              44.604s
golangci-lint (v2.15.0)        0 issues   (21/11/2026)
```

Los comandos de Go corren dentro de `client/`, que es el módulo (ADR-0009). CI en
`main` (`b70a524`) en verde, con los PRs #45–#53 mergeados. Estos números se citan tal
como se observaron; este registro no volvió a ejecutar la suite.

**No verificado, y por eso no se afirma.** El efecto visual —que la terminal muestre
la notificación, en qué versión de Windows Terminal, con `allowOSC777` o
`bellStyle: "notification"`— no se inspeccionó en una terminal real: lo declara
pendiente el propio documento, en `docs/cli-testing.md:431-433`, y la matriz lo marca
como "a mano" y "parcial" en `docs/cli-testing.md:509-510`. Lo que sí está fijado por
test es la forma del frame y la elección de `auto`, que es lo único que un pipe puede
observar. La supresión del toast mientras la ventana tiene el foco (PR #20012 de
Windows Terminal) también queda pendiente de confirmación manual, como advierte
`docs/cli-testing.md:473-476`.

## Acceptance Criteria

- ✅ AC1: `--notify=auto` usa el frame en una terminal que el entorno identifica como
  capaz de notificar y el bell en cualquier otra; la selección es una función pura de
  un `Lookup` inyectado, así que ningún test depende de la máquina donde corre
  (`client/internal/notify/notify.go:106-119`,
  `TestResolveTurnsAutoIntoWhatTheTerminalCanDo`, `TestSinkWritesTheResolvedSignal`).
- ✅ AC2: `auto` nunca sondea la terminal y no escribe nada para descubrir soporte.
  `Detect` recibe solo el `Lookup` y no tiene escritor (`client/internal/notify/frame.go:56-72`);
  el `Sink` escribe únicamente en `Notify`, y solo para un evento mostrado
  (`client/internal/notify/notify.go:150-160`, `client/internal/cli/watch.go:195-209`).
  Lo pinean `TestDetectReadsOnlyWhatTheTerminalPublishes` (siete entornos, ninguno
  con consulta) y `TestWatchNotificationsLeaveTheStreamsAlone` (ningún byte extra en
  stdout ni en stderr con `auto`). Ningún test puede observar la consola, así que la
  ausencia de sondeo se sostiene en la forma del código, no en una aserción de
  runtime; se dice acá en vez de insinuarlo.
- **Gap explícito (AC3): el documento no es el que nombra el criterio.** El
  criterio pide que el documento de pruebas manuales lleve la tabla por terminal, el
  paso de habilitación de Windows Terminal, la nota del bell y el párrafo de tmux. Las
  cuatro piezas existen y son correctas, pero viven en **`docs/cli-testing.md`** —
  tabla en `docs/cli-testing.md:445-456`, habilitación y `bellStyle` en
  `:458-476`, tmux y "ninguno de estos ajustes lo toca el cliente" en `:478-486`—,
  no en `docs/manual-testing.md`, que es el recorrido del relay y no menciona la
  notificación en ninguna línea. La razón de la desviación es que el documento de
  pruebas manuales del cliente es `docs/cli-testing.md`; así lo dice el propio cuerpo
  del ticket ("en `docs/cli-testing.md` (paso 13)"), así lo nombran los tickets 05 y
  06, y así lo declara `docs/cli-flow.md:139-142`. Se registra como gap de forma, no
  de contenido: si la intención era realmente `docs/manual-testing.md`, la tabla falta
  ahí.
- ✅ AC4: el flag y sus cuatro modos están listados donde se documenta el watch
  (`docs/cli-flow.md:35`, `:115-124`, `client/internal/cli/cli.go:66`,
  `client/internal/cli/watch.go:28`), y ADR-0017 queda citado en el punto donde se
  describe la decisión (`docs/cli-flow.md:138`, `:352`, `docs/cli-testing.md:425`,
  `ARCHITECTURE.md:153`). Nota registrada: la cita es **nominal**, no un enlace
  markdown, que es el registro que usa el resto de `docs/cli-flow.md` para los ADR.
- ✅ AC5: el documento de flujo del cliente no gana lo que no necesita. La tabla de
  capacidades no está en el mapa: `docs/cli-flow.md:139-142` la remite a
  `docs/cli-testing.md`. El paso 8 describe el desvío de `auto` en dos líneas, sin
  duplicar la tabla ni la prosa de `bellStyle`/`allowOSC777`/tmux. Misma nota que
  AC3 sobre el nombre del documento destino.
