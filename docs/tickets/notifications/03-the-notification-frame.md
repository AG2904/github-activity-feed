# Ticket 03 - El frame de la notificación

## Resumen

`--notify=osc` deja de ser un valor aceptado y mudo y pasa a escribir un frame OSC
por evento mostrado del vivo, con el protocolo que la terminal es conocida por
entender. El frame lo construye un solo constructor, `notify.Frame(protocol,
event) []byte`, que recibe el evento y no strings: así ninguna llamada puede
entregarle texto que se saltee el saneamiento, y el `ESC` que la terminal obedece
es siempre el del programa (ADR-0017).

El texto es la frase plana de `render.Sentence` —la misma que compone la tarjeta—
más el asunto y el repositorio; la URL no viaja. Cada campo pasa por
`render.Clean`, un `;` se vuelve espacio, los overrides bidi se descartan, el
título se corta a 64 runas y el cuerpo a 200.

La forma del frame queda fijada por `client/internal/notify/frame_test.go`, un test
unitario en el paquete: el byte que va a la consola no se puede observar desde un
pipe, así que se pinea en el borde donde se produce. El ticket queda en
`Status: ready-for-human` porque su primer criterio —ver la notificación en una
terminal real, anotando terminal y versión en `docs/cli-testing.md`, paso 13— es
un chequeo manual que todavía no tiene evidencia fechada.

## Cambios Realizados

### client/internal/notify/frame.go

- **`Protocol`** con cuatro valores: `NoProtocol` (el entorno no identificó la
  terminal), `OSC9`, `OSC777` y `OSC99`. El cero significa "no hay respuesta",
  no "inventar una".
- **`Detect(lookup Lookup) Protocol`** elige leyendo solo lo que la terminal ya
  publica: `KITTY_WINDOW_ID` o `TERM=xterm-kitty` dan `OSC99`; `WT_SESSION` da
  `OSC777`; `TERM_PROGRAM` en `iTerm.app`, `ghostty` o `WezTerm`, y
  `TERM=xterm-ghostty`, dan `OSC9`; cualquier otra cosa da `NoProtocol`. No hay
  secuencia de consulta ni sonda, por la razón que el ADR registra: una sonda
  escribe la respuesta de la terminal en un scrollback que la sesión no puede
  limpiar.
- **Los literales del frame**: `introducer = "\x1b]"` y `terminator = "\a"`. Son
  el único `ESC` y el único `BEL` que el programa emite, y de ahí sale la
  propiedad que sostiene el argumento de seguridad: uno de cada uno, y ningún
  byte de control dentro de un campo.
- **Los presupuestos**: `titleLimit = 64` y `bodyLimit = 200` runas.
  `messageSeparator = " — "` une título y cuerpo en los protocolos que llevan un
  solo campo.
- **`Frame(protocol, event)`** es la única constructora y despacha a una de tres
  plantillas fijas: `777;notify;<título>;<cuerpo>`, `99;;<mensaje>` y
  `9;<mensaje>`, todas envueltas por `frame()`. `NoProtocol` cae en `OSC 9` —la
  secuencia más extendida— porque `--notify=osc` pidió un frame explícitamente;
  las terminales que no la entienden la descartan.
- **`field(text, limit)`** es el saneamiento y vive dentro del frame, no en el
  llamador: `render.Clean` primero, después un `strings.Map` que convierte `;` en
  espacio y descarta los overrides bidi, y por último `clamp`.
- **`isBidiOverride`** cubre U+202A–U+202E y U+2066–U+2069, la clase que
  `render.Clean` predata.
- **`clamp(text, limit)`** corta sobre `[]rune`, nunca en medio de un rune.
- **`bodyText(event)`** arma el cuerpo como asunto más repositorio unidos por
  ` · `, y omite el repositorio cuando es `nil` o vacío. La URL no se lee.

### client/internal/notify/frame_test.go

Siete tests pinen las reglas del frame, y tres más las decisiones vecinas:

| Test | Qué fija |
| --- | --- |
| `TestFrameShape` | Corre sobre `OSC9`, `OSC777` y `OSC99`: exactamente un `\x1b`, exactamente un `\a`, el frame empieza con `\x1b]` y termina con `\a`, y ningún campo extraído lleva un byte de control. |
| `TestFrameNeverLetsEventTextStartASequence` | El payload hostil `"\x1b]9;owned\x07\x1b[2K\x9bé"` en `Actor`, `Assignee`, `Subject` y `Repository` produce un solo introductor y un solo terminador; ningún campo lleva byte de control ni el `;` del programa. Es el caso de inyección: el texto no puede empezar una secuencia propia. |
| `TestFrameTurnsTheSemicolonIntoASpace` | `"break; the; fields"` llega como `"break  the  fields · AG2904/github-activity-feed"`: el `;` no puede reescribir la separación título/cuerpo de `OSC 777`, y el frame sigue teniendo exactamente dos campos. |
| `TestFrameClampsTitleAndBody` | Un asunto de 500 `ñ` deja el título en 64 runas y el cuerpo en 200, con `utf8.Valid(frame)` como guarda de que el corte no partió un rune (y, por lo tanto, de que la escritura no puede quedarse a mitad de carácter). |
| `TestFrameDropsBidiOverrides` | `"safe\u202eevil\u2066text"` sale como `safeeviltext`: los nueve caracteres de U+202A–202E y U+2066–2069 no aparecen en el frame y el texto visible de alrededor sobrevive. |
| `TestFrameNeverCarriesTheURL` | Para los tres protocolos, el frame no contiene la URL del evento ni la apertura de hyperlink `\x1b]8;;`. |
| `TestFrameTextIsTheSentenceAndTheSubject` | En `OSC 777` el título es `maria.perez merged fix/memory-leak into main` y el cuerpo `Tidy the parser · AG2904/github-activity-feed`: la frase plana del renderer, el asunto y el repositorio, en ese orden. |
| `TestUnidentifiedTerminalGetsTheWidestFrame` | `Frame(NoProtocol, …)` empieza con `\x1b]9;` y sigue teniendo un solo introductor: el fallback documentado, no un frame inventado. |
| `TestFrameOmitsTheSeparatorWhenTheBodyIsEmpty` | Un evento sin asunto ni repositorio en `OSC 9` da exactamente `\x1b]9;maria.perez release.published\a`, sin separador colgando. |
| `TestDetectReadsOnlyWhatTheTerminalPublishes` | Diez casos sobre el `lookup` inyectado: kitty por las dos señales, Windows Terminal, iTerm2, WezTerm, Ghostty por las dos suyas, y `Apple_Terminal`, `xterm-256color` y un entorno vacío sin protocolo. Ningún caso depende de la máquina. |

Los helpers `frameFields`, `hasControlByte` y `utf8.Valid` son los que permiten
afirmar lo que la terminal leería en vez de comparar contra el frame entero, y
`hasControlByte` define "byte de control" como piden el ticket y el ADR: C0
(`< 0x20`), DEL (`0x7f`) y C1 (`0x80–0x9f`).

### client/internal/notify/notify.go

El sink es lo que convierte el frame en el único byte que la sesión escribe fuera
de los flujos:

- `resolve(mode, lookup)` es pura: `OSC` conserva el protocolo detectado (o
  `NoProtocol`, que en `Frame` cae en `OSC 9`), `Auto` devuelve el frame cuando el
  entorno identifica una terminal y el bell cuando no, y `Bell`/`Off` no detectan
  nada.
- `New(mode, out, escapes, lookup)` es el único constructor del sink. Un `Off`
  anula el writer; un modo que no rinde también. Si la consola no actúa sobre
  escapes, el frame no se escribe: `Auto` cae al bell que sí puede entregar y
  `OSC` explícito queda en silencio, porque imprimir la secuencia literal sería
  peor que no notificar.
- `Notify(event)` escribe `\a` en modo `Bell` y `Frame(s.protocol, event)` en modo
  `OSC`. Un sink `nil`, sin writer o con un fallo de escritura no dice nada: el
  error se descarta, nunca se reporta, nunca se reintenta y nunca cambia un código
  de salida.

### client/internal/notify/notify_test.go

- `TestResolveTurnsAutoIntoWhatTheTerminalCanDo`: seis casos, incluido que `osc`
  sin protocolo detectado sigue en `OSC` —el fallback es de `Frame`, no de
  `resolve`— y que `bell` nunca detecta.
- `TestSinkWritesTheResolvedSignal`: el sink se comporta como un valor de (modo,
  entorno, writer). `off` escribe `""`, `bell` escribe `"\a"`, `osc` en kitty
  escribe el frame de `OSC 99`, `osc` sin protocolo escribe `\x1b]9;…`, y `auto`
  elige una de las dos según el entorno.
- `TestSinkNeverWritesAFrameWhereEscapesAreNotUnderstood`: con `escapes=false`,
  `osc` escribe `""`, `auto` escribe `"\a"` y `bell` sigue sonando. Es la prueba
  de que el frame se descarta en silencio cuando el destino no lo entiende.
- `TestSinkSwallowsAFailedWrite`: un writer que rechaza toda escritura no hace
  panic ni reporta: la degradación del ADR, ejecutada.

### client/internal/cli/watch.go

La costura que hace real el frame:

- El sink se construye una vez, con el resto de las decisiones fijas del proceso;
  la consola (`CONOUT$` en Windows, `/dev/tty` en el resto) se abre solo si el
  modo no es `off`, y sin consola todo es no-op.
- `stream()` llama a `signal.Notify(event)` **después** de que `out.paint()`
  escribió la tarjeta y solo cuando `accept()` dijo `shown`. El backfill y
  `feed history` comparten el writer de tarjetas y nunca notifican, y un evento
  que el filtro descartó tampoco: la regla es "mostrado", no "recibido".
- Un fallo de la señal no se propaga como error de la sesión: el `stream` sigue
  leyendo.

### client/test/notify_test.go

La mitad que sí se ve desde un pipe:

- `TestWatchRefusesAnUnknownNotifyValue`: `--notify loud` sale con `2`, stdout
  vacío, y el mensaje `feed watch: --notify "loud" is not one of off, bell, osc or
  auto` más el uso con `--notify <off|bell|osc|auto>`.
- `TestWatchAcceptsEveryNotifyMode`: los cuatro valores parsean antes que nada más
  falle (`--relay ://bad` sale con `1`, no con `2`).
- `TestWatchUsageNamesEveryNotifyMode`: el `--help` nombra los cuatro valores y la
  línea `--notify starts in bell`.
- `TestWatchNotificationsLeaveTheStreamsAlone`: la tarjeta de un watch con
  `--notify` en cualquiera de los cuatro modos es byte-idéntica a la de una
  corrida sin flag —el default `bell`—, y ese feed no lleva un `\a` ni un escape.
  Es la prueba, del lado del proceso, de que la señal no agrega un byte a los
  eventos y de que no aparece donde un pipe la pueda leer; el sink escribe en la
  consola y nunca en los flujos.

### docs/cli-flow.md

- El diagrama de `watch` suma `notify.Sink.Notify(event)` después de la escritura
  de la tarjeta, hacia la consola.
- El punto 7 describe la señal como segunda decisión de salida de la sesión, con
  el sink, la consola, la regla "mostrado" y el fallo que no es error.
- El punto 8 describe el frame y su protocolo por terminal, el fallback a `OSC 9`
  cuando el entorno no identifica nada, la plantilla fija sobre `render.Clean`, el
  `;` que se vuelve espacio, los bidi descartados, los cortes a 64 y 200 runas, la
  URL que no viaja, el pedido de modo VT en la consola de Windows y la referencia
  a ADR-0017. La tabla de capacidades queda remitida a `docs/cli-testing.md`.
- El invariante "La notificación no es salida" de §6 repite la propiedad en una
  línea: `feed watch | jq` y `feed watch 2> log` reciben lo mismo con el flag
  prendido o apagado, y el frame no puede empezar una secuencia con texto del
  evento.
- §5 suma las filas de `internal/notify/notify.go` y `internal/notify/frame.go`
  al mapa de archivos.

### docs/cli-testing.md

- El paso 13 cubre `--notify`: los cuatro valores, `bell` como default, la
  comparación de `out.txt`/`err.txt` contra una corrida con `--notify=off` y la
  tabla de lo que la señal respeta (backfill, historial, evento filtrado, sin
  consola). El frame se describe con el texto que lleva y la URL que no lleva.
- La tabla "Qué terminal entiende qué" fija `OSC 9` para iTerm2, Ghostty y
  WezTerm, `OSC 777` para Windows Terminal 1.26+ con `allowOSC777`, `OSC 99` para
  kitty, los dos caminos de Windows Terminal (secuencia y bell convertido en
  toast) y el bell como respuesta de GNOME Terminal, Alacritty y Terminal.app.
- El párrafo de tmux dice que la secuencia no pasa por defecto y que el cliente no
  la envuelve ni toca la configuración; el de `auto` dice que no inventa
  protocolo ni pregunta nada.
- Una nota explícita deja el chequeo visual pendiente de una mano humana: qué
  terminal y qué versión se usó. La matriz de casos por ticket marca el frame como
  "parcial (la forma y la elección en `internal/notify`; el efecto visual a mano)".

## Comportamiento resultante

Con un evento mostrado del vivo, `--notify=osc` escribe un frame —una
notificación— con el protocolo detectado. Notación: `\x1b` es ESC (0x1b) y `\a` es
BEL (0x07); el resto son bytes literales del programa.

```text
OSC 777 (WT_SESSION)
\x1b]777;notify;maria.perez merged fix/memory-leak into main;Tidy the parser · AG2904/github-activity-feed\a

OSC 9 (iTerm2, Ghostty, WezTerm, o entorno no identificado)
\x1b]9;maria.perez merged fix/memory-leak into main — Tidy the parser · AG2904/github-activity-feed\a

OSC 99 (kitty)
\x1b]99;;maria.perez merged fix/memory-leak into main — Tidy the parser · AG2904/github-activity-feed\a
```

- **El título es la frase de la tarjeta.** Sale de `render.Sentence`, la misma
  fuente que la tarjeta coloreada, así que la notificación y el feed no pueden
  describir un evento distinto. El cuerpo es el asunto y el repositorio, unidos
  por ` · `; con cuerpo vacío el frame no arrastra el separador
  (`\x1b]9;maria.perez release.published\a`).
- **Solo `OSC 777` tiene título y cuerpo separados.** `OSC 9` y `OSC 99` llevan un
  solo mensaje y el programa lo compone con ` — `; ninguna de las dos puede hacer
  que el texto del evento cambie dónde termina el título.
- **Ningún campo puede reescribir el frame.** El texto del evento pasa por
  `render.Clean`, que descarta C0, DEL y C1 —`ESC` y `BEL` incluidos— y convierte
  salto de línea y tab en espacio; después el frame cambia cada `;` por un espacio
  y descarta los overrides bidi. Un payload que es una secuencia completa
  (`\x1b]9;owned\x07\x1b[2K\x9bé`) llega como caracteres inertes: un solo
  introductor, un solo terminador.
- **El tamaño está acotado.** Título 64 runas, cuerpo 200, cortados sin partir un
  rune.
- **La URL y el hyperlink no viajan.** La notificación dice qué pasó; el link
  clickeable sigue estando en la tarjeta.
- **En una terminal que no entiende la secuencia no aparece nada y el watch sigue.**
  El cliente no consulta ni prueba el soporte: el frame se escribe y el emulador lo
  descarta. Si la consola del proceso no actúa sobre escapes, `osc` no escribe el
  frame y `auto` rinde el bell; sin consola adjunta el sink entero es no-op.
- **Nada de esto toca los flujos.** Con el mismo evento, `feed watch | jq` y
  `feed watch 2> log` reciben exactamente lo mismo con `--notify=osc`, `bell`,
  `auto` u `off`: el frame va al dispositivo de consola y un fallo de escritura se
  traga, sin error, sin reintento y sin tocar la línea `stopped · …`.

## Verificación

```text
gofmt -l .                (en client/, sin salida)
go vet ./...              (en client/, sin salida)
go test -count=1 ./...    (en client/, exit 0)
  ok  github.com/AG2904/github-activity-feed/client/internal/activity  2.268s
  ok  github.com/AG2904/github-activity-feed/client/internal/cli       1.308s
  ok  github.com/AG2904/github-activity-feed/client/internal/notify    1.198s
  ok  github.com/AG2904/github-activity-feed/client/internal/render    0.801s
  ok  github.com/AG2904/github-activity-feed/client/internal/sse       1.398s
  ok  github.com/AG2904/github-activity-feed/client/test              44.604s
```

- **golangci-lint v2.15.0** —la versión que corre CI— sobre `client/`: **0 issues**
  (21/11/2026).
- **CI en `main` (`b70a524`) en verde**, con los PRs #45–#53 mergeados.
- `client/go.mod` sigue sin un solo `require`, y `os/exec` aparece solo en
  `client/test/harness_test.go` y `client/test/main_test.go`: el cliente que se
  distribuye no arranca ningún proceso.

**No verificado.** El efecto visual —una notificación del sistema por tarjeta
mostrada en una terminal que entiende la secuencia— no está observado: no hay
evidencia fechada de una terminal y una versión concretas, y ningún test puede
verla porque el frame va a la consola y no a un flujo. Ese es el primer criterio de
aceptación, y quedó cerrado con la observación de la Preview 1.26 registrada en
`docs/cli-testing.md`, paso 13. No se observaron, en cambio, los bytes reales de una
consola de Windows en modo VT: lo que está fijado es la forma del frame y la
decisión de no escribir cuando la consola lo rechaza.

### Chequeo a mano — observación del dueño

El único chequeo a mano de este ticket —el visual, ver la notificación del sistema
en una terminal que entiende la secuencia— **se hizo y pasó**: el 9 de diciembre de
2026, en **Windows Terminal Preview 1.26.3133.0** con
`compatibility.allowOSC777: true`, `--notify osc` produjo una notificación del
sistema por tarjeta mostrada. El banner se ve unos segundos y después queda en el
centro de notificaciones, que es como Windows presenta un toast: no es un recorte
del cliente ni un frame a medias.

La primera pasada no pudo cerrarlo porque la sesión corría sobre **Windows Terminal
1.25.3131.0**, que no implementa `OSC 777` ni `bellStyle: "notification"`; con la
Preview 1.26 el mismo binario mostró la notificación. Eso confirma, de paso, el
hallazgo de entorno: lo que decide si el frame se ve es la terminal que lo recibe,
y una terminal que no implementa la secuencia la descarta en silencio. El segundo
hallazgo, que vale igual: dentro de la terminal embebida de otra aplicación el byte
del bell sale pero esa consola no lo convierte en sonido; en una Windows Terminal
real suena. No es un fallo del cliente.

El resto de la verificación de este registro es la de la suite del cliente, con la
evidencia citada arriba; este chequeo manual no la reemplaza ni la vuelve a
escribir.

## Acceptance Criteria

- ✅ AC1: `--notify=osc` produce una notificación del sistema por evento mostrado
  del vivo en una terminal soportada, con el chequeo a mano y la terminal usada
  anotados en `docs/cli-testing.md`. Observado el 9 de diciembre de 2026 en
  **Windows Terminal Preview 1.26.3133.0** con `compatibility.allowOSC777: true`:
  una notificación por tarjeta mostrada, y la nota quedó en el paso 13 junto a la
  tabla de capacidades. La forma del frame sigue fijada por
  `client/internal/notify/frame_test.go`.
- ✅ AC2: el frame lleva exactamente un introductor y un terminador
  (`TestFrameShape` sobre los tres protocolos, más `TestUnidentifiedTerminalGetsTheWidestFrame`).
- ✅ AC3: ningún byte de control aparece dentro de un campo. `ESC`, `BEL` y C1
  (`\x9b`) están en el payload hostil de
  `TestFrameNeverLetsEventTextStartASequence`, que además verifica que ningún
  campo lleve `;`; el salto de línea y el tab los convierte en espacio
  `render.Clean` —`TestClean` en `client/internal/render/render_test.go`, casos
  "newline becomes a space" y "tab becomes a space"—, que `field()` aplica antes
  de componer el frame.
- ✅ AC4: un payload fabricado como secuencia completa produce un frame y ningún
  introductor extra: `TestFrameNeverLetsEventTextStartASequence` cuenta un solo
  `\x1b` y un solo `\a` con `Actor`, `Assignee`, `Subject` y `Repository`
  hostiles.
- ✅ AC5: un `;` en un campo se renderiza como espacio, así que el título y el
  cuerpo no pueden reescribirse: `TestFrameTurnsTheSemicolonIntoASpace` afirma el
  cuerpo exacto `"break  the  fields · AG2904/github-activity-feed"` y que el
  frame de `OSC 777` sigue teniendo dos campos.
- ✅ AC6: el título se corta a 64 runas y el cuerpo a 200, y un asunto largo no
  trunca a mitad de rune ni deja la escritura a medias:
  `TestFrameClampsTitleAndBody` con 500 `ñ`, `utf8.Valid(frame)` y los conteos
  exactos.
- ✅ AC7: los overrides bidi se descartan y la URL y el hyperlink no aparecen en
  ningún frame: `TestFrameDropsBidiOverrides` (los nueve caracteres de
  U+202A–202E y U+2066–2069) y `TestFrameNeverCarriesTheURL` (la URL y la apertura
  `\x1b]8;;` ausentes en los tres protocolos). El markup tampoco puede aparecer:
  el frame no compone ninguno, es texto plano más los literales del programa, y
  `bodyText` no lee `event.URL`.
- ✅ AC8: en una terminal sin soporte el frame se descarta en silencio —no llega un
  byte al feed y el watch sigue—: `TestSinkNeverWritesAFrameWhereEscapesAreNotUnderstood`
  (una consola sin escapes no recibe el frame; `auto` rinde el bell) y
  `TestWatchNotificationsLeaveTheStreamsAlone` (la tarjeta es byte-idéntica en los
  cuatro modos y el feed no lleva `\a` ni escapes). El descarte del lado
  del emulador no es observable desde el proceso; `TestUnidentifiedTerminalGetsTheWidestFrame`
  documenta ese camino como decisión, y el efecto visual sigue en AC1.
- ✅ AC9: la elección de protocolo por terminal está en el documento de flujo
  (`docs/cli-flow.md`, punto 8, con `OSC 99`/`OSC 777`/`OSC 9` y las variables de
  entorno que las deciden) y el contrato del frame es trazable a
  `docs/adr/0017-notifications-are-an-escape-sequence-not-a-process.md`, citado
  desde ese punto, desde §6 del mismo documento y desde el paso 13 de
  `docs/cli-testing.md`.
- ✅ AC10: el cliente distribuido sigue sin importar ningún paquete que arranque
  procesos: `os/exec` solo aparece en `client/test/harness_test.go` y
  `client/test/main_test.go`, y `client/go.mod` no declara un solo `require`.
