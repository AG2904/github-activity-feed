# El flujo del CLI

Cómo se mueve un dato por el CLI en Go: qué archivo hace qué, en qué orden, y qué
invariantes sostienen el conjunto. Está escrito para alguien que abre `client/` por
primera vez y quiere entender el código, no para justificar decisiones —eso último
vive en [`docs/adr/`](adr/) y en [`ARCHITECTURE.md`](../ARCHITECTURE.md)—.

El relay está del otro lado del cable y tiene su propio mapa:
[`docs/relay-flow.md`](relay-flow.md).

Si se prefiere ver antes de leer, hay tres diagramas versionados:

- `.archify/architecture-cli-20261209-194500/cli.html` — los roles del CLI y cómo se
  conectan con el relay.
- `.archify/architecture-file-calls-cli-20261209-194800/file-calls.html` — cada
  archivo de `client/` como nodo y cada flecha con el nombre de la llamada que la
  cruza.
- `.archify/sequence-cli-relay-20261025-122635/cli-relay.html` — la secuencia de
  llamadas entre el CLI y el relay: backfill, stream, reconexión y `history`.

## 1. Los dos recorridos

El CLI tiene dos caminos de lectura y un arranque. Todo lo demás son hojas.

### 1.1 Una conexión en vivo (`feed watch`)

```
terminal ──feed watch──▶ cmd/feed/main.go (signal.NotifyContext)
                              │ cli.Run(os.Args[1:], stdout, stderr, version)
                              ▼
                         internal/cli/cli.go · cli.Run
                              │ despacho: watch | history
                              │ flags de watch: --relay --user --repo
                              │                 --backfill <n> --no-color --json
                              │                 --notify <off|bell|osc|auto>
                              │                 (bell por defecto)
                              │ banner "watching <url> · backfill <n>" en stderr
                              ▼
                         internal/cli/watch.go · watch()
                              │
                              │ primera conexión, si --backfill > 0:
                              │   GET /history ──▶ backfill() ──▶ N filas
                              │   oldest first, el vivo sigue debajo
                              ▼
                              loop
                              │
                              ├──▶ stream() ──▶ GET /stream (sin Last-Event-ID)
                              │                      │ aceptada: "connected · …"
                              │                      │ en stderr, la primera vez
                              │                      ▼
                              │                 idleReader(5 min)
                              │                      │
                              │                      ▼
                              │                 internal/sse · Reader.Next()
                              │                      │ data:
                              │                      ▼
                              │                 emitter.accept()
                              │                   ├─ activity.Parse()
                              │                   ├─ Filter.Match()
                              │                   └─ emitter.paint()
                              │                      ├─ render.Palette.Event()
                              │                      └─ o payload crudo (--json)
                              │                      ▼
                              │                 stdout: el evento
                              │                      │
                              │                      ▼
                              │                 notify.Sink.Notify(event)
                              │                      └─ la consola: el bell o el frame OSC
                              │
                              └── error ──▶ backoff 1 → 30 s ──▶ vuelve al loop

     Toda salida de watch() —Ctrl-C incluido— pasa por el defer que imprime
     "stopped · …" en stderr: una línea de cuenta, no una despedida.
```

Paso por paso:

1. **`client/cmd/feed/main.go`** es el borde del proceso: crea un contexto que se
   cancela con `Ctrl-C`, llama a `cli.Run()` y sale con el código que este devuelve.
   El interior nunca llama a `os.Exit`: si lo hiciera, ningún test podría ejercitarlo
   sin matar el proceso de test. Un segundo `Ctrl-C` vuelve a poner el manejador por
   defecto, así que un run colgado se puede matar igual.
2. **`client/internal/cli/cli.go`** es el despachador. El flag set raíz solo conoce
   `--version`; los subcomandos parsean los suyos. `feed` a secas imprime el uso y
   sale con `2`, y un subcomando desconocido hace lo mismo, con el nombre entre
   comillas. El contrato de flujos es fijo: **stdout lleva eventos** (y la versión,
   con `--version`), **stderr lleva el banner, las líneas de sesión, los avisos y los
   errores**.
3. **`watch()`** arma el destino (`--relay`, después `$RELAY_URL`, después
   `http://localhost:3000`), escribe en stderr la primera línea de la sesión —el
   banner `watching <url> · backfill <n>`, al que se agregan ` · user <login>` y
   ` · repo <owner/name>` en ese orden cuando los flags están puestos— y construye el
   `emitter` con las tres decisiones que no cambian durante la vida del proceso:
   paleta con o sin color, `--json` sí o no, y el filtro local. El `emitter` también
   cuenta lo que se muestra; esa cuenta es lo que dice la línea `connected · …` tras
   la primera conexión y lo que cierra la sesión con `stopped · …`.
4. **`backfill()`** corre antes de la primera conexión y pide `/history` una sola vez,
   para que la terminal no arranque en blanco: imprime hasta `--backfill <n>` filas
   (diez por defecto, `0` lo apaga) y las muestra oldest first, así el vivo sigue abajo
   en orden. Es best-effort a propósito: un relay que todavía no contesta deja la
   terminal como está y la conexión siguiente vuelve a preguntar; un historial que sí
   se leyó no se pide dos veces.
5. **`stream()`** hace el `GET /stream` y sostiene esa conexión hasta que se cae, el
   relay se calla, o el contexto se cancela. Envuelve el body en un `idleReader` y le
   pasa el lector al parser SSE. Cada `Next()` produce un payload y el `emitter`
   decide qué hacer con él: `accept()` qué es, `paint()` cómo se escribe.
6. **`emitter`** (en `emitter.go`) es la política de salida en un solo lugar. `accept()`
   responde dos cosas distintas: si el payload es **válido** —parseó como evento,
   aunque el filtro lo descarte, y eso es lo que resetea el backoff— y si se **muestra**
   —lo decide `Filter.Match()`—. Un payload que no parsea **no es un error**: es
   inválido y se ignora, porque un frame roto no puede tumbar un watch. Si se muestra,
   `paint()` imprime el payload tal cual (`--json`) o lo renderiza como la tarjeta de
   tres líneas —la frase, el título con las etiquetas al frente, el contexto— más la
   URL cuando no hay hyperlink, y lo suma a la cuenta de lo mostrado.
7. **La señal** (`internal/notify`) es la segunda decisión de salida de la sesión:
   qué le dice a alguien que no está mirando la terminal que algo pasó. `watch()`
   la construye con el modo de `--notify` —`off`, `bell`, `osc` o `auto`; `bell` por
   defecto— y con la consola del proceso (`CONOUT$` en Windows, `/dev/tty` en el
   resto), abierta solo si el modo la pide; sin consola no hay dónde escribir y
   todo es no-op. `stream()` la despierta **después** de que la tarjeta se
   escribió y solo para un evento del vivo: el backfill y el historial comparten
   `paint` y nunca rinden, y un evento que el filtro descartó tampoco, porque la
   regla es "mostrado", no "recibido". Un fallo al escribirla no es un error de la
   sesión.
8. **La secuencia del terminal** (`internal/notify/frame.go`) es lo que `osc`
   escribe: un frame —una notificación— por evento mostrado del vivo. El protocolo
   se elige de lo que la terminal ya publica, nunca de una consulta: `OSC 99` para
   kitty (`KITTY_WINDOW_ID`, `TERM=xterm-kitty`), `OSC 777` para Windows Terminal
   (`WT_SESSION`), y `OSC 9` para iTerm2, Ghostty y WezTerm (`TERM_PROGRAM`,
   `TERM=xterm-ghostty`). Cuando el entorno no identifica la terminal, `osc` usa
   `OSC 9`, la secuencia más extendida: la que no la entiende la descarta. El
   frame es una plantilla fija —un solo introductor y un solo terminador, ambos
   del programa— sobre campos que pasan por `render.Clean`: un
   `;` se vuelve espacio, los overrides bidi se descartan, el título se corta a 64
   runas y el cuerpo a 200, y la URL nunca viaja. La consola de Windows se pide en
   modo VT; si lo rechaza, el frame no se escribe y `auto` cae al bell. La razón
   entera está en
   ADR-0017. `auto` no inventa un protocolo: elige ese frame cuando el entorno
   identifica una de esas terminales y el bell cuando no. La tabla de qué
   terminal entiende qué —incluidos los dos caminos de Windows Terminal 1.26,
   `OSC 777` y el bell convertido en toast— vive en `docs/cli-testing.md`, no en
   este mapa.
9. **El loop** decide qué hacer con el error. Un error `fatal` (URL inválida, stdout
   cerrado) sale con `1`. Todo lo demás se reintenta: primero se calcula la espera,
   después se duerme, y se vuelve a llamar a `stream()`. Si `ctx` se canceló en
   cualquier punto, el retorno es `0`, no un error. Cualquiera sea el camino de
   salida —`Ctrl-C` incluido—, el `defer out.summarize(stderr)` imprime la última
   línea de la sesión: `stopped · <n> events · <k> merged · <a> assigned · <c> closed ·
   <d> dismissed` cuando se mostró algo, `stopped · no events` cuando no. Los conteos
   son de eventos **mostrados**, filtro incluido: la respuesta a "qué vi", no a "qué
   mandó el relay".
10. **`backoff`** arranca en un segundo, duplica hasta un techo de treinta, y suma un
   jitter de hasta un cuarto del paso. Una conexión que entregó al menos un evento
   válido resetea la escalera, así que un corte aislado vuelve a esperar un segundo.

### 1.2 Una consulta al historial (`feed history`)

```
terminal ──feed history──▶ cli.Run ──▶ internal/cli/history.go · history()
                                             │ flags: --relay --user --repo
                                             │        --no-color --json | --group-by-repo
                                             │ target = relay + "/history"
                                             ▼
                                        GET /history ──▶ relay
                                             │ 200
                                             ▼
                                        storedHistory() ──▶ emitter.shown()
                                             │  filtra --user y --repo, descarta
                                             │  las filas que no parsean
                                             ▼
                                        --json:           writeArray, bytes crudos
                                        --group-by-repo:  render.Palette.Grouped
                                        sin flag:         render.Palette.Event,
                                                          newest first
```

- **`history()`** hace una sola request y no reintenta: es una pregunta puntual, no
  una suscripción. Un `200` es éxito; cualquier otro código es un error con el status
  en stderr y salida `1`.
- **El filtro es local, igual que en el stream.** `--user` y `--repo` se aplican sobre
  las filas que el relay sirvió, con el mismo `Filter`, así que `feed watch --user` y
  `feed history --user` no pueden contestar cosas distintas sobre la misma persona.
- **`--json` escribe un array de payloads crudos**, uno por evento mostrado, en el
  orden en que el relay los sirvió. Cada elemento son los bytes que llegaron: nada se
  re-serializa, así que claves, `null` y el timestamp en milisegundos quedan intactos.
  El filtro igual se aplica, porque crudo es una forma y no una exención.
- **Sin `--json` el historial se muestra**, newest first: la misma tarjeta
  `Palette.Event()` que usa el vivo, porque un reporte se lee desde arriba.
- **`--group-by-repo`** reemplaza ese render por uno agrupado: un encabezado por
  repositorio en orden alfabético, y las filas sin repositorio al final, sin encabezado,
  porque no hay nombre que inventarles (ADR-0010).
- **`--json` y `--group-by-repo` juntos son un error de uso** (`2`), con el
  razonamiento en el mensaje: agrupar es presentación, y la salida cruda no tiene.

### 1.3 Códigos de salida

| Código | Cuándo |
| --- | --- |
| `0` | éxito; también `Ctrl-C`, `--help` y `--version` |
| `1` | el relay respondió distinto de `200`, falló el transporte, o stdout dejó de aceptar bytes |
| `2` | error de uso: subcomando faltante o desconocido, flag inválida, combinación inválida |

Un watch que no puede conectarse **no** sale: reintenta indefinidamente. Morirse
porque el relay estaba reiniciando es peor que esperar.

## 2. El modelo

### 2.1 `activity.Event` — el contrato, del lado del cliente

`client/internal/activity/activity.go`. Los mismos nueve campos que emite el relay,
con diferencias de representación:

| Campo | Tipo en Go | Notas |
| --- | --- | --- |
| `Type` | `string` | `pr.merged`, `issue.assigned`, `issue.closed` o `issue.dismissed`; el CLI no valida el conjunto |
| `Repository` | `*string` | `nil` solo para una fila anterior a la columna |
| `Branch` | `*string` | `nil` en una asignación, en un cierre, en una fila anterior a la columna, o si el payload no traía `head.ref` usable (ADR-0013) |
| `Actor` | `string` | |
| `Subject` | `string` | |
| `Assignee` | `*string` | `nil` cuando el evento no tiene uno |
| `Labels` | `[]string` | va entre corchetes al frente del título |
| `URL` | `string` | |
| `When` | `time.Time` | ya parseado con `time.RFC3339` |

`Parse()` es la única puerta: rechaza un payload que no sea JSON, uno al que le falte
`type`, `actor`, `subject`, `url` o `when`, y uno cuyo `when` no parsea. Un evento a
medio llenar no se renderiza: se descarta. `branch` y `repository` son suplementarios:
ausentes o `null` no rechazan el evento, y el renderer cae en la frase derivada del
tipo. `labels` ausente queda `nil`, distinto de
una lista vacía solo en el modelo: el renderizador lee la longitud, así que las dos
formas imprimen el título sin un `[]` vacío.

El verbo de la frase sale del tipo: `merged [<branch>] into main`, `assigned [to
<assignee>]`, `closed`, y `dismissed as not planned`. Los dos cierres son noticias
distintas —resuelto o descartado— y la tarjeta lo dice, porque el motivo que GitHub
reporta viaja en el tipo (ADR-0016).

### 2.2 `activity.Filter` — el filtro local

El relay es un broadcast: manda todo a todos y cada cliente filtra para sí
(ADR-0001). `Filter{User, Repository}` es ese filtro, y `Match()` aplica la misma
regla que `/history?user=`:

- `User` compara contra `Actor` **o** `Assignee` — involucramiento, nunca un tercer
  rol. Es exacto y sensible a mayúsculas.
- `Repository` compara contra el campo del evento; un `Repository` nulo no matchea
  ningún filtro de repositorio (ADR-0010).
- Un filtro vacío deja pasar todo.

Que las dos reglas coincidan no es casualidad: si divergieran, `feed watch --user`
y `feed history --user` contestarían cosas distintas sobre la misma persona.

## 3. Las reglas de la conexión

`client/internal/sse/sse.go` es el único código de protocolo del CLI, y el único
lugar donde un cambio en el formato de los frames puede romperlo (ADR-0007).

- **Solo importa `data:`.** El parser junta las líneas `data:` de un frame y las une
  con `\n`, como manda el formato. `id:`, `event:`, `retry:` y los comentarios se
  ignoran. Un frame que termina en EOF sin su línea en blanco igual cuenta.
- **El `id:` se ignora a propósito.** Nest lo escribe en cada mensaje con un contador
  que arranca en `0` en cada conexión: no identifica nada. Un cliente genérico lo
  leería como `Last-Event-ID` y lo ofrecería como posición de reanudación, que no
  existe. El CLI nunca manda ese header, y la suite lo verifica.
- **El heartbeat del relay es un comentario**, y el parser ya los salteaba: el relay
  ganó liveness sin que el cliente cambiara una línea (ADR-0007, ticket 08 del relay).
- **El silencio es muerte después de cinco minutos.** `idleReader` reinicia su timer
  con cada byte; si expira, cierra el body y el error se traduce a
  `no bytes for 5m0s`. Con un heartbeat cada quince segundos, un stream sano nunca
  se acerca al límite: el timeout cubre una conexión que muere dentro del intervalo,
  o un relay que deja de escribir sin cerrar el socket.
- **La reconexión es del cliente.** Backoff exponencial de 1 a 30 segundos con
  jitter, reset cuando llegó un evento válido. El relay no guarda historia por
  conexión, así que reconectar deja un hueco que solo `/history` puede llenar.
- **No hay timeout de request.** La conexión es por definición larga; el único reloj
  es el del `idleReader`.

## 4. El cableado (procesos, no llamadas)

- **`client/cmd/feed/main.go`** — señales, `os.Exit`, y el único lugar que conoce
  `os.Args` y `os.Stdout`/`os.Stderr`. La versión entra por
  `-ldflags "-X main.version=<v>"` y por defecto es `dev`.
- **`client/go.mod`** — módulo anidado, `go 1.27.3`, **sin un solo `require`**: el
  cliente se construye con la biblioteca estándar y nada más (ADR-0008, ADR-0009).
  Por eso todos los comandos de Go se corren dentro de `client/`.
- **`client/internal/cli/terminal_windows.go` y `terminal_other.go`** — dos builds de
  la misma función con build tags. En Windows `isTerminal` pregunta por el console
  mode y, si puede, prende `ENABLE_VIRTUAL_TERMINAL_PROCESSING` con un
  `SetConsoleMode` cargado por `LazyDLL`; si el console lo rechaza, devuelve `false`
  y no se emite un solo escape. En el resto de las plataformas alcanza con
  `ModeCharDevice`.
- **`client/internal/cli/console_windows.go` y `console_other.go`** — dos builds de
  la misma función: el dispositivo de consola del proceso (`CONOUT$` en Windows,
  `/dev/tty` en el resto), o `nil` cuando no hay ninguno. Es el destino de la señal
  y no de los flujos, que es lo que permite notificar sin ensuciar `feed watch |
  jq` ni un stderr redirigido a un log.
- **`client/test/`** — la suite no importa paquetes internos: compila dos binarios y
  les habla por la costura del proceso.

## 5. Mapa de archivos

| Archivo | Rol | Lo llama |
| --- | --- | --- |
| `client/cmd/feed/main.go` | el borde del proceso: señales y código de salida | la shell |
| `client/internal/cli/cli.go` | el despacho, los códigos de salida y la regla de color | el proceso |
| `client/internal/cli/watch.go` | la conexión en vivo: abrir, leer, mostrar, reconectar | el despacho |
| `client/internal/cli/history.go` | la consulta puntual: una request y sus tres salidas | el despacho |
| `client/internal/cli/emitter.go` | la política de salida: qué se muestra y cómo se escribe | los dos comandos y el backfill |
| `client/internal/cli/retry.go` | la política de reconexión: cuánto esperar, qué no se reintenta | la conexión en vivo |
| `client/internal/cli/idle.go` | la guarda de silencio: la conexión muda se da por muerta | la conexión en vivo |
| `client/internal/cli/backfill.go` | la primera conexión llena la pantalla | la conexión en vivo |
| `client/internal/cli/stored.go` | el historial como filas crudas | los dos caminos de lectura |
| `client/internal/cli/terminal_windows.go` | la terminal en Windows: es consola, y aprende escapes | la regla de color |
| `client/internal/cli/terminal_other.go` | la terminal en el resto | la regla de color |
| `client/internal/notify/notify.go` | la política de señal: qué rinde y qué no | el watch |
| `client/internal/notify/frame.go` | detección del terminal y el frame OSC | `osc` |
| `client/internal/cli/console_windows.go` | la consola del proceso, en Windows | la señal |
| `client/internal/cli/console_other.go` | la consola del proceso, en el resto | la señal |
| `client/internal/sse/sse.go` | frames SSE a payloads | la conexión en vivo |
| `client/internal/activity/activity.go` | el contrato: el evento y su filtro | los dos comandos |
| `client/internal/render/render.go` | la tarjeta de un evento | los dos comandos |
| `client/internal/render/grouped.go` | el reporte por repositorio | el historial |
| `client/test/main_test.go` | compila los dos binarios con `-ldflags` | `go test` |
| `client/test/harness_test.go` | el relay falso de la suite | toda la suite |
| `client/test/e2e_test.go` | los casos, siempre a través del binario | `go test` |
| `client/test/security_test.go` | los contratos de borde: bytes de control, redirects y status | `go test` |
| `client/tools/build.mjs` | los cuatro binarios con versión | `npm run` |

La tabla dice **qué es** cada archivo, no qué funciones tiene. Los nombres viven
en el código, que es la única fuente que no se puede desincronizar; esto es el
mapa para saber dónde mirar sin abrir cinco archivos. Si un archivo cambia de rol,
cambia la fila; si solo cambia un nombre adentro, la tabla no se toca.

## 6. Los invariantes que no se ven en el código

Son las cosas que un lector nuevo rompe sin querer. Cada una tiene su ADR.

- **stdout es un contrato, no un log.** Lleva eventos y nada más (más la versión con
  `--version`); el banner, la línea `connected` de la primera conexión, los avisos de
  reconexión, la línea `stopped` de la salida y los errores van a stderr, en texto
  plano y sin TTY-gating —una sesión redirigida a un log merece la misma narración
  que una terminal—. Eso es lo que hace seguros `feed watch | jq` y `feed watch | tee`.
- **La notificación no es salida.** El bell y el frame OSC se escriben en el
  dispositivo de consola, nunca en stdout ni en stderr: el sink no tiene handle de
  ninguno de los dos, así que `feed watch | jq` y `feed watch 2> log` reciben lo
  mismo con `--notify` prendido o apagado. La tarjeta y la narración las compara
  `TestWatchNotificationsLeaveTheStreamsAlone` sobre las dos corrientes, y un
  subtest repite la comparación con `--json`. La regla es "mostrado", no "recibido": el backfill
  y `feed history` no rinden, y un evento filtrado tampoco. El frame es una
  plantilla fija sobre campos limpiados, con un solo introductor y un solo
  terminador del programa: el texto del evento no puede empezar una secuencia
  propia. `bell` es el default y `--notify=off` es cómo se silencia; una señal que
  no se puede entregar se descarta, y ninguna señal cambia un código de salida
  (ADR-0017).
- **La sesión se narra tres veces y nada más.** Un banner al arrancar, una sola
  línea `connected` tras la primera conexión —una reconexión dice
  `watch: reconnected`, nunca un segundo `connected`— y una línea de cuenta al salir.
  No hay heartbeat ni spinner: repetir en una terminal de append-only es tinta
  permanente, y el silencio ya está contestado por los avisos de reconexión y por el
  tiempo de la última tarjeta.
- **`--json` no re-serializa.** Escribe el payload tal como llegó. Pasar por
  `json.Marshal` reordenaría claves y podría cambiar la forma de un `null` o del
  timestamp en milisegundos.
- **El color es del terminal, no del programa.** `--no-color`, `NO_COLOR`, o stdout
  que no es un `*os.File` o no es una consola: cualquiera de las tres apaga los
  escapes. Un pipe recibe texto plano.
- **El texto del relay llega a la terminal sin bytes de control.** Los campos de un
  evento vienen del relay tal como lo guardó, y un terminal ejecuta los C0, DEL y C1
  que la paleta jamás escribiría. `Clean` los descarta —y convierte un salto de línea
  o un tab en un espacio, porque también partirían la tarjeta— antes de componer la
  tarjeta, el encabezado agrupado, la línea de URL y el frame de la notificación, así
  la única fuente de escapes sigue siendo el programa. `--json` es la excepción
  deliberada: escribe el payload tal como llegó.
- **Tampoco el texto ajeno llega crudo por un error.** El `status` de una respuesta
  no es texto propio: `printable` lo vacía de bytes de control antes de que el error
  se imprima en stderr, que es texto plano. Y un redirect no se sigue: `relayClient`
  devuelve el 3xx como una respuesta que salió mal, porque el destino lo eligió quien
  contestó, no quien configuró `--relay`.
- **Un frame que no es un evento no es una falla.** Se descarta en silencio. Un error
  de escritura en stdout sí es fatal: no tiene sentido seguir leyendo para nadie.
- **El filtro local no inventa reglas.** Es actor-o-assignee, igual que el historial.
  Cambiar una de las dos lados exige cambiar la otra.
- **No hay reanudación.** El `id:` se ignora y no se persiste cursor; el hueco entre
  reconexiones lo llena `feed history`, no el stream. `--backfill` no cambia eso:
  cubre la primera conexión, no las siguientes, y nunca pide el historial dos veces.
  Fingir continuidad sería mentir sobre lo que el relay guarda.
- **El interior no conoce el proceso.** `cli.Run` recibe `args`, `stdout` y `stderr`
  como parámetros y devuelve el código; nadie adentro toca `os.Args` ni `os.Exit`.
- **Cero dependencias.** Si `go.mod` gana un `require`, alguien rompió ADR-0008 sin
  decirlo. Es barato de chequear y es una propiedad, no un detalle.
- **El módulo está anidado.** `go build ./...` no corre desde la raíz del repo: hay
  que entrar en `client/` (ADR-0009).

## 7. Qué no está en este mapa

- **El relay** — tiene su propio mapa en [`docs/relay-flow.md`](relay-flow.md).
- **Los tickets del CLI**: 06 (la primera conexión no es una pantalla en blanco),
  07 (el historial renderizado y sus filtros) y 08 (distribuir el binario) están
  cerrados, y este mapa describe el resultado. Lo que sigue abierto es publicar
  artefactos.
- **CI y release**: el workflow de CI compila el cliente y lo chequea en cuatro
  capas —gofmt, `go vet`, golangci-lint (errcheck, goimports, revive, govet y
  staticcheck; la config y sus exclusiones documentadas viven en
  `client/.golangci.yml`) y la suite con `-race`. Los chequeos estáticos también
  corren en local: `npm run cli:lint` para `go vet` y `npm run cli:lint:static`
  para golangci-lint, con la misma versión que fija CI (v2.15). Publicar binarios
  sigue siendo manual, con `npm run cli:dist`.
- **El detalle de los colores**: la paleta por rol vive en `render.go` —cian para las
  personas, verde para la integración, amarillo para la asignación, blanco para el
  cierre resuelto y rojo para el descarte, azul para la rama
  —la ubicación que importa—, magenta para las etiquetas —la razón, cálida sin la
  alarma del rojo— y gris para el repositorio, el conector y el tiempo— y no cambia el
  flujo.
- **La elección del relay**: `--relay` o `$RELAY_URL`; el resto de la configuración
  es del lado del relay.

## 8. Por dónde empezar a leer

Si se cuenta con veinte minutos y se quiere entender el cliente de punta a punta,
este orden funciona:

1. `client/internal/activity/activity.go` — el contrato, que es de lo que habla todo
   lo demás.
2. `client/internal/sse/sse.go` — sesenta y seis líneas de protocolo, y el lugar donde
   un cambio de frame rompe todo.
3. `client/internal/cli/watch.go` — el flujo: request, lectura, reconexión. Y al lado
   `emitter.go`, `retry.go` e `idle.go`, que son los tres mecanismos que usa.
4. `client/internal/cli/history.go` y `stored.go` — el otro camino: una request, el
   mismo filtro y las tres salidas.
5. `client/internal/render/render.go` — cómo un evento se vuelve una tarjeta.
6. `client/internal/cli/cli.go` — el despacho, los códigos de salida y el contrato de
   stdout/stderr.
7. `client/test/e2e_test.go` y `harness_test.go` — la suite es la especificación
   ejecutable: un `fakeRelay` de `httptest` y binarios reales, nunca imports internos.

Para ejecutarlo y ver el resultado, desde `client/`:

```bash
go build -o feed ./cmd/feed          # o, desde la raíz: npm run cli:build
./feed watch   --relay http://localhost:3000
./feed watch   --relay http://localhost:3000 --backfill 20
./feed history --relay http://localhost:3000
./feed history --relay http://localhost:3000 --json
./feed history --relay http://localhost:3000 --group-by-repo
GOOS=windows GOARCH=amd64 go build -o feed.exe ./cmd/feed
```

El relay tiene que estar arriba; los pasos para levantarlo y alimentarlo con un
webhook firmado están en [`docs/manual-testing.md`](manual-testing.md). En Windows el
binario es `feed.exe`, y `go test ./...` compila los dos binarios de prueba y tarda
alrededor de dos minutos. `npm run cli:test` corre la suite local sin `-race`, para
que el loop sea rápido; en CI la misma suite corre con `-race`, que instrumenta el
proceso de test —los binarios hijos que arma el harness son procesos aparte y
quedan fuera del detector de carreras—.

El recorrido a mano, caso por caso y con la salida esperada de cada uno, está en
[`docs/cli-testing.md`](cli-testing.md); el del sistema completo —relay y CLI
hablándose— en [`docs/end-to-end-testing.md`](end-to-end-testing.md).
