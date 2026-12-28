# Ticket 01 - El watch puede sonar

## Resumen

`feed watch` gana `--notify`, que acepta `off`, `bell`, `osc` y `auto` y arranca en
`bell`. La regla que introduce es una sola: **un bell por evento mostrado del vivo**,
y ni una señal para el backfill, para `feed history` ni para un evento que el filtro
local descarta, porque la regla es "mostrado", no "recibido". La señal se escribe en
el dispositivo de consola al que el proceso está atado —`CONOUT$` en Windows,
`/dev/tty` en el resto— y nunca en stdout ni en stderr, así que los dos flujos siguen
siendo el mismo contrato: la tarjeta que cruza stdout es la misma con la señal
prendida que con `--notify=off`. Sin consola adjunta todo es no-op, y una señal que no
se puede entregar se descarta: no se reporta, no se reintenta y no cambia el código de
salida ni la cuenta `stopped · …`. No se lanza ningún proceso y no se agrega ninguna
dependencia (ADR-0017).

La implementación entró junto con los tickets 02–04 de la misma feature en los PRs
#45–#53, con `main` en `b70a524` y CI en verde. Este ticket construye el flag, el sink
y su punto de llamada; los bytes de `osc` y `auto` llegaron después, con los tickets 03
y 04 (`client/internal/notify/frame.go`), así que el estado intermedio que describe el
ticket —"`osc` y `auto` se aceptan y se comportan como `off`"— ya no es el del
repositorio.

## Cambios Realizados

### `client/internal/notify/notify.go` — las cuatro modalidades y el sink

- `Mode` es un enum con los cuatro valores (`Off`, `Bell`, `OSC`, `Auto`) y `modes`
  (líneas 35-44) es la única tabla que los nombra con su ortografía. `Parse` (línea 46)
  es la puerta cerrada del flag, y `Values` (57) y `Syntax` (62) derivan de esa tabla a
  través de `names` (69): el uso del flag y el mensaje de rechazo no pueden aceptar un
  valor que no nombran, ni nombrar uno que no aceptan.
- `Sink` guarda tres cosas: el modo ya resuelto, el protocolo y el writer. `New`
  (línea 127) abre la decisión una sola vez por proceso: `Off` deja el writer en `nil`
  (todo no-op), `Auto` se resuelve contra el entorno en `resolve` (106) —frame cuando
  una terminal conocida lo publica, bell cuando no—, y una consola que no interpreta
  escapes no recibe frame: en `Auto` cae al bell, y en `osc` explícito queda en
  silencio.
- `Notify` (línea 150) es el único punto que escribe: `\a` para `bell`, un `Frame` por
  evento para `osc`, nada cuando el writer es `nil`. El error de escritura se descarta
  con `_, _ =`, que es la forma en código del "nunca es el error de la sesión": no hay
  reintento porque no hay bucle, y no hay código de salida que dependa del resultado.
- La detección es sólo de entorno (`Detect`, en `frame.go`) sobre las variables que la
  terminal ya publica; no hay secuencia de consulta ni sonda, así que nada escribe una
  respuesta ajena en un scrollback que la sesión no puede limpiar.

### `client/internal/cli/watch.go` — el flag y el punto de llamada

- La línea de uso del subcomando nombra el flag y su conjunto
  (`--notify <off|bell|osc|auto>`) y declara el default en la misma línea de ayuda:
  "`--notify starts in bell`: every shown live event rings, and the bell carries no
  event text" (línea 28). `addNotifyFlag` se llama junto a los demás flags (34).
- `notify.Parse` corre **antes** del banner y **antes** de abrir nada (líneas 41-46):
  un valor desconocido imprime `feed watch: --notify "loud" is not one of off, bell,
  osc or auto`, la línea de uso y devuelve `2`. Un typo es un error de uso, no un watch
  que retiene la terminal sin rendir.
- La consola se abre sólo si el modo la pide (`if mode != notify.Off`, línea 70) y el
  sink se construye en el borde del proceso con `os.Getenv` como lookup
  (línea 73: `notify.New(mode, device, escapes, os.Getenv)`).
- `stream` recibe el sink (línea 158) y lo despierta **después** de que la tarjeta se
  escribió y sólo para un evento mostrado: `accept` → `if !shown { continue }` (201) →
  `paint` (204) → `signal.Notify(event)` (209). El backfill corre en `watch()` antes
  de `stream` y no recibe el sink en ningún momento.

### `client/internal/cli/cli.go` — el default

- `defaultNotify = "bell"` (línea 120), con la razón escrita al lado: el bell es la
  única señal que no lleva ni un byte del evento. `addNotifyFlag` (126) es una función
  propia para que el default sea fijable por un test: el bell va al dispositivo de
  consola, así que ningún pipe puede observar en qué modo terminó un watch que no
  nombró el flag.
- `printUsage` (línea 62) nombra `--notify <off|bell|osc|auto>` en la línea de
  `feed watch` (línea 66) y no en la de `feed history`: el historial es una pregunta,
  no una suscripción.

### `client/internal/cli/console_windows.go` y `client/internal/cli/console_other.go` — el destino de la señal

- Dos builds de la misma función `console()` (línea 23 en Windows, 20 en el resto) que
  devuelven el dispositivo de consola del proceso y si interpreta escapes.
- Windows abre `CONOUT$` y pregunta con `isTerminal`, que es la ruta que pide
  `ENABLE_VIRTUAL_TERMINAL_PROCESSING`; si la consola lo rechaza, `escapes` queda en
  `false`, el frame no se escribe y el bell —un carácter, no una secuencia— sigue
  funcionando.
- Fuera de Windows abre `/dev/tty` e informa `escapes = true`: una terminal de control
  parsea lo que se le manda.
- Sin dispositivo —un servicio, una tarea programada, CI sin tty— devuelve `nil` y el
  watch simplemente no tiene dónde rendir: el sink lo trata como no-op.

### `client/internal/notify/frame.go` — el estado de `osc` y `auto` (tickets 03 y 04)

Este archivo no pertenece a este ticket, pero el registro no puede describir el
repositorio sin él: `Detect` (línea 60), `Frame` (81) y `field` (129) son los que hoy
dan bytes a `osc` y `auto`. La plantilla es fija —un introductor y un terminador del
programa—, cada campo pasa por `render.Clean`, un `;` se vuelve espacio, los overrides
bidi se descartan, el título se corta a 64 runas y el cuerpo a 200, la URL no viaja y
un entorno que no identifica la terminal cae en `OSC 9`. Por eso el sink escribe hoy
donde el ticket decía "silencio": la parte de este ticket es el flag, el default, el
bell y el punto de llamada, no el frame.

### `client/test/notify_test.go` — la costura del proceso

Cuatro casos, todos a través del binario compilado, que es donde el flag y los códigos
de salida son observables:

- `TestWatchRefusesAnUnknownNotifyValue`: `--notify loud` sale con `2`, stdout vacío y
  stderr con el mensaje exacto, `usage: feed watch` y `--notify <off|bell|osc|auto>`.
- `TestWatchAcceptsEveryNotifyMode`: los cuatro valores parsean; con `--relay ://bad`
  la corrida llega al fallo de URL y sale con `1`, que es la prueba de que el modo
  pasó el flag y de que la señal no cambió el código.
- `TestWatchUsageNamesEveryNotifyMode`: `--help` nombra los cuatro valores y la frase
  del default (`--notify starts in bell`).
- `TestWatchNotificationsLeaveTheStreamsAlone`: la misma tarjeta contra el mismo relay
  falso, con `off`, `bell`, `osc` y `auto`, es byte por byte igual a la corrida sin
  modo nombrado, y ninguno de los dos textos lleva el `\a` ni un `\x1b`.

`client/test/harness_test.go` cierra el resto: `silenceSignal` (líneas 534-553) agrega
`--notify off` a todo watch que no nombre el flag —y deja intacto al que sí lo
nombra, o a un `--help`—, así que la suite no hace sonar la consola del desarrollador
y el default se fija donde corresponde, en `internal/cli`.

### `client/internal/notify/notify_test.go`, `client/internal/notify/frame_test.go` y `client/internal/cli/notify_flag_test.go` — lo que un pipe no puede ver

- `notify_test.go`: `TestResolveTurnsAutoIntoWhatTheTerminalCanDo` (la elección como
  función pura del lookup inyectado), `TestSinkWritesTheResolvedSignal` (qué bytes
  salen en cada combinación de modo, entorno y writer),
  `TestSinkNeverWritesAFrameWhereEscapesAreNotUnderstood` (un frame no va a una consola
  que lo imprimiría literal; el bell sí) y `TestSinkSwallowsAFailedWrite` (un writer
  que rechaza todo no produce error ni pánico).
- `frame_test.go`: `TestDetectReadsOnlyWhatTheTerminalPublishes`, `TestFrameShape`,
  `TestFrameNeverLetsEventTextStartASequence`, `TestFrameTurnsTheSemicolonIntoASpace`,
  `TestFrameClampsTitleAndBody`, `TestFrameDropsBidiOverrides`,
  `TestFrameNeverCarriesTheURL`, `TestFrameTextIsTheSentenceAndTheSubject`,
  `TestUnidentifiedTerminalGetsTheWidestFrame` y
  `TestFrameOmitsTheSeparatorWhenTheBodyIsEmpty`.
- `notify_flag_test.go`: `TestWatchNotifyStartsAsABell` pide a `addNotifyFlag` el
  `DefValue` que el comando registra y comprueba que además parsea como `notify.Bell`.

### `docs/cli-flow.md` — la señal como política de salida, explícitamente no salida

- §1.1 suma dos pasos al recorrido: el 7 (línea 115) describe `internal/notify` como
  la segunda decisión de salida de la sesión, con el modo, la consola, la apertura
  perezosa y el no-op sin consola; el 8 (125) describe el frame, la detección por
  entorno y el reparto de protocolos por terminal.
- §1.1 paso 7 y §6 dejan escrita la regla que el ticket pide: la señal se despierta
  después de la tarjeta, sólo para el vivo, porque "la regla es 'mostrado', no
  'recibido'".
- §5 nombra los cuatro archivos nuevos con su rol (`notify/notify.go`,
  `notify/frame.go`, `console_windows.go`, `console_other.go`), y §4 explica por qué
  son dos builds de la misma función.
- §6 gana el invariante **"La notificación no es salida"** (líneas 343-352): el bell y
  el frame van al dispositivo de consola y nunca a stdout ni a stderr, `feed watch |
  jq` y `feed watch 2> log` reciben lo mismo con `--notify` prendido o apagado,
  `bell` es el default y `--notify=off` es cómo se silencia, una señal que no se puede
  entregar se descarta y ninguna señal cambia un código de salida.

### `docs/cli-testing.md` — el chequeo a mano

- Paso 2 (línea 64) suma la fila del rechazo: `./feed watch --notify loud` → `2`,
  stdout vacío, el mensaje y el uso en stderr.
- Paso 13 (desde la línea 379) es nuevo y entero del tema: valor que toma el flag, el
  default, cómo comprobar que la señal no ensucia los flujos comparando `out.txt` y
  `err.txt` contra una corrida con `--notify=off`, y la tabla de casos que la suite no
  puede ver (ningún flag, silenciarla, backfill, `history`, evento filtrado, sin
  consola, `osc`, `auto` identificado y `auto` sin identificar), con la advertencia de
  que la consola no se ve desde un pipe.
- La tabla de capacidades por terminal y los ajustes de cada una quedan en ese mismo
  paso, no en el mapa del flujo, y la tabla de cobertura final (líneas 508-510) marca
  las filas de la señal como "a mano" o "parcial" en vez de darlas por probadas.

## Comportamiento resultante

- `feed watch` sin flag suena: un bell por tarjeta del vivo, después de que la tarjeta
  cruzó stdout. `--notify=off` no escribe nada; el resto de los modos no cambia la
  tarjeta ni el código de salida.
- `--notify loud` sale con `2`, stdout vacío, y stderr con
  `feed watch: --notify "loud" is not one of off, bell, osc or auto` más el uso, que
  nombra los cuatro valores; `feed watch --help` nombra los mismos cuatro y dice que el
  watch arranca en `bell`.
- Un watch redirigido recibe exactamente la misma tarjeta con `off`, `bell`, `osc` o
  `auto`: el único byte de diferencia va al dispositivo de consola.
- La cuenta de la sesión no cambia: `connected · …` y `stopped · …` siguen saliendo del
  `emitter`, que cuenta eventos mostrados, y `notify` no lo ve. `Ctrl-C` con un modo
  prendido sigue saliendo con `0`.
- Sin consola adjunta el watch funciona igual y la señal no tiene dónde escribir;
  `console()` devuelve `nil` y `Sink.Notify` retorna sin tocar el writer.
- Una señal que falla se descarta en silencio: no hay mensaje, no hay reintento y no
  hay código de salida distinto. El cliente no lanza ningún proceso —`os/exec` aparece
  sólo en `client/test/harness_test.go` y `client/test/main_test.go`, que son el
  arnés— y `client/go.mod` sigue sin un solo `require`.
- Desviación respecto del texto del ticket: `osc` y `auto` ya no se comportan como
  `off`. El frame de `client/internal/notify/frame.go` les da bytes, y
  `docs/cli-flow.md` §1.1 paso 8 y `docs/cli-testing.md` Paso 13 los documentan como
  vivos. Lo que este ticket dejó es el flag, el default `bell`, el bell real, el sink
  de consola y el punto de llamada; el texto "hasta su propio ticket" describe un
  estado intermedio de la rama.

## Verificación

Evidencia ejecutada en `client/`:

```text
gofmt -l .                sin salida
go vet ./...              sin salida
go test -count=1 ./...    exit 0
                          ok  activity  2.268s
                          ok  cli       1.308s
                          ok  notify    1.198s
                          ok  render    0.801s
                          ok  sse       1.398s
                          ok  test     44.604s
```

`golangci-lint` v2.15.0 —la versión que fija CI—: **0 issues** (21/11/2026). En el
primer intento marcó dos parámetros sin usar en `internal/notify/notify_test.go`
(`revive unused-parameter`), corregidos en el código y no con `//nolint`. CI en `main`
(`b70a524`) en verde, con los PRs #45–#53 mergeados.

No ejecutado acá: `go test -race ./...`, que exige cgo y esta máquina no tiene gcc ni
clang; lo corre el job `client` de CI (`go test -count=1 -race ./...`). Tampoco hay
ejecución que pruebe el sonido: el bell va al dispositivo de consola y no a un flujo,
así que esa parte se sostiene en la verificación manual del dueño y en los tests
unitarios del sink, no en la suite.

### Chequeo a mano — observación del dueño

Los casos que la suite no puede ver se resolvieron con una **observación manual del
dueño** en esta sesión y en esta máquina: **Windows Terminal 1.25.3131.0**, con
`bellStyle: "all"`. Lo que sigue es lo observado, sin reinterpretar:

- Con `--notify bell` y también con el default —sin nombrar el flag—, un evento
  mostrado del vivo imprimió la tarjeta y sonó la campanada: se oyó el sonido y
  parpadeó la ventana, porque `bellStyle` estaba en `"all"`.
- `--backfill 10 --notify bell` imprimió las tarjetas guardadas en silencio, sin
  una sola campanada; la campanada llegó con el primer evento vivo posterior.
- Con `--user nadie --notify bell` y un evento crítico almacenado, no hubo tarjeta
  ni campanada; el control positivo con el login real (`--user AG2904`) sí mostró
  tarjeta y campanada.
- `feed history` no emitió señal, y `feed history --notify bell` salió con `2`.
- Hallazgo de entorno: corrido dentro de la terminal embebida de otra aplicación,
  el byte del bell sale igual pero esa consola no lo convierte en sonido; en una
  Windows Terminal real suena. No es un fallo del cliente: es la terminal que
  hospeda el proceso.

El resto de la verificación de este registro es la de la suite del cliente, con la
evidencia citada arriba; estos chequeos manuales no la reemplazan ni la vuelven a
escribir.

## Acceptance Criteria

- ✅ AC1: `feed watch` sin flag rinde una vez por evento mostrado del vivo y
  `--notify=off` no rinde ninguna; el bell es audible y el default está fijado. La
  campanada la confirmó el dueño en una consola de Windows el 5 de diciembre de 2026
  con `--notify bell`. En la sesión de este registro se reobservó con `--notify bell`
  y con el default —sin nombrar el flag—: un evento mostrado del vivo imprimió la
  tarjeta y sonó la campanada, observada como sonido audible más parpadeo de ventana
  porque `bellStyle` estaba en `"all"` (Windows Terminal 1.25.3131.0). Con la
  salvedad de que "audible" es propiedad de la consola que hospeda el proceso: en la
  terminal embebida de otra aplicación el byte del bell sale igual pero esa consola
  no lo convierte en sonido. El default lo fija
  `TestWatchNotifyStartsAsABell` (`client/internal/cli/notify_flag_test.go`), y que
  `off` no escribe nada y que `bell` escribe exactamente `\a` lo fija
  `TestSinkWritesTheResolvedSignal` (`client/internal/notify/notify_test.go`, subtests
  "off writes nothing" y "bell writes the bell").
- ✅ AC2: un valor desconocido sale con `2` e imprime la línea de uso que nombra los
  cuatro aceptados, y `feed watch --help` muestra los mismos cuatro. Lo fijan
  `TestWatchRefusesAnUnknownNotifyValue` (código, stdout vacío, mensaje exacto,
  `usage: feed watch` y `--notify <off|bell|osc|auto>`),
  `TestWatchAcceptsEveryNotifyMode` y `TestWatchUsageNamesEveryNotifyMode`, todos en
  `client/test/notify_test.go`.
- ✅ AC3 (primera mitad): ningún modo agrega un byte de señal a stdout, y `--notify`
  tampoco cambia la tarjeta. `TestWatchNotificationsLeaveTheStreamsAlone`
  (`client/test/notify_test.go`) compara la corrida con `off`, `bell`, `osc` y `auto`
  contra la corrida sin modo nombrado y exige el mismo texto, sin `\a` y sin `\x1b`.
- ✅ AC3 (segunda mitad): la identidad byte por byte **de stderr** y la de `--json`
  están fijadas por el mismo test desde el 9 de diciembre de 2026.
  `TestWatchNotificationsLeaveTheStreamsAlone` (`client/test/notify_test.go`)
  devuelve las dos corrientes de cada corrida (`cardRun`), normaliza lo único que
  dos corridas no pueden compartir —el puerto del relay falso que el banner
  imprime— y exige que stderr sea idéntico entre la corrida con modo y la corrida
  con `off`, sin `\a` ni `\x1b`; un subtest `json` hace lo mismo con `--json`
  comparando `off` contra `bell`. El guion usa un `when` fijo (`notifyWhen`) para
  que las dos corridas produzcan los mismos bytes, y el test aborta si stderr
  viniera vacío, para que la comparación no pueda pasar por vacuidad. La suite
  completa del cliente pasó después del cambio: `gofmt` sin salida, `go vet` limpio
  y los seis paquetes en `ok`.
- ✅ AC4: el backfill y `feed history` nunca rinden. Observado por el dueño:
  `--backfill 10 --notify bell` imprimió las tarjetas guardadas en silencio, sin una
  sola campanada, y la campanada llegó con el primer evento vivo posterior; `feed
  history` no emitió señal, y `feed history --notify bell` salió con `2` —el flag no
  existe en el subcomando de historial, así que ahí el rechazo es un error de uso y
  nunca una señal. El código lo dice también: `backfill()`
  (`client/internal/cli/backfill.go`) no recibe sink, `history()`
  (`client/internal/cli/history.go`) no construye ninguno y `watch()` construye el
  sink después del backfill y lo pasa sólo a `stream()`. Ningún test lo cubre —
  `--notify` aparece únicamente en `client/test/notify_test.go` y en
  `client/test/harness_test.go`, y el harness silencia todo watch que no lo nombre—:
  el criterio queda cerrado por la observación manual, no por la suite.
- ✅ AC5: un evento filtrado no se señala. Observado por el dueño: con `--user nadie
  --notify bell` y un evento crítico almacenado, no hubo tarjeta ni campanada; el
  control positivo con el login real (`--user AG2904`) sí mostró tarjeta y campanada.
  En el código, `stream()` llama a `signal.Notify` sólo después de `if !shown {
  continue }` y de `paint` (`client/internal/cli/watch.go:195-209`), así que la regla
  "mostrado, no recibido" está en el código; el chequeo a mano está escrito en
  `docs/cli-testing.md:413` y es el que se hizo. Ningún test corre un watch con
  `--user` y un modo activo.
- ✅ AC6: sin consola adjunta el modo es no-op y los códigos de salida no cambian.
  `TestWatchRingsNowhereWithoutAConsole` (`client/test/notify_test.go`) arranca el watch
  con el dispositivo de consola ausente —`DETACHED_PROCESS` en Windows, `Setsid` en
  Unix, en `client/test/noconsole_test.go` y sus dos archivos por plataforma— y compara
  la corrida con `--notify bell` contra la corrida con `--notify off`: stdout, stderr
  (con el puerto del relay falso normalizado) y el código de salida tienen que ser
  idénticos, y ningún byte de control puede aparecer en ninguno de los dos flujos. La
  premisa se comprobó en esta máquina con una sonda: con `DETACHED_PROCESS` abrir
  `CONOUT$` falla con "The handle is invalid", así que el sink queda con writer nulo y el
  no-op es el que se observa, no el que se argumenta. Los códigos de salida ya estaban
  fijados por `TestWatchAcceptsEveryNotifyMode` y por
  `TestWatchNotificationsLeaveTheStreamsAlone`; esto agrega el caso que faltaba, y nada
  del código de producción cambió para cerrarlo. La observación manual de esta sesión no
  cubre este caso: el watch corrió con consola adjunta, y el hallazgo de la terminal
  embebida —el byte del bell sale pero esa consola no lo convierte en sonido— es un caso
  distinto, de consola adjunta que no interpreta el bell, no del no-op sin dispositivo.
- ✅ AC7: una señal que no se puede entregar no aparece como error, no se reintenta y no
  cambia la cuenta `stopped · …`. `TestSinkSwallowsAFailedWrite`
  (`client/internal/notify/notify_test.go`) pasa un writer que rechaza toda escritura y
  exige que no haya pánico ni reporte; `Sink.Notify` descarta el error con `_, _ =` y se
  llama una sola vez por evento mostrado (`client/internal/cli/watch.go:209`), así que
  no hay reintento; y la cuenta la produce `emitter.summarize`, que la señal no toca
  —esta última parte es estructural: ningún test compara la línea `stopped · …` entre
  una corrida con modo y una sin él—.
- ✅ AC8: el cliente sigue saliendo con `0` en `Ctrl-C` con un modo prendido. `endSession`
  (`client/test/e2e_test.go:636-654`) manda `SIGINT` y exige `0` fuera de Windows, y
  `TestWatchNotificationsLeaveTheStreamsAlone` es el caso que corre los cuatro modos por
  esa ruta; CI ejecuta la suite en `ubuntu-latest`, así que ese camino es el que se
  verifica. En Windows la suite termina la sesión por el camino de stdout cerrado, que
  exige `1`, y ahí el `Ctrl-C` no se ejercita.
- ✅ AC9: el documento de flujo describe la señal como parte de la política de salida y
  dice explícitamente que no es salida, con la regla "mostrado, no recibido"
  (`docs/cli-flow.md:115-142` y el invariante de §6, líneas 343-352), y el documento de
  pruebas manuales gana el chequeo del bell a mano (`docs/cli-testing.md`, Paso 13 desde
  la línea 379, con la tabla de casos y la tabla de capacidades por terminal).
- ✅ AC10: el cliente distribuido no importa ningún paquete que lance procesos. `os/exec`
  aparece sólo en `client/test/harness_test.go:11` y `client/test/main_test.go:6` —el
  arnés que compila y maneja los binarios—, y `client/go.mod` no tiene un solo
  `require`. Es una propiedad verificada por inspección del árbol, no una prueba
  automatizada: la spec la declara propiedad de revisión y ninguna suite la fija.
