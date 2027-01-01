# Probar el CLI a mano

Guía para ejecutar el binario de `client/` y verificar con las manos lo que los
tickets 01 a 05 construyeron. La suite e2e prueba lo mismo de forma automatizada,
compilando el binario real y hablándole por HTTP con un relay falso; esto es para
cuando se quiere ver el cable, probar el propio relay o mostrar el sistema a alguien.

Si lo que se quiere es probar el sistema completo —relay incluido—, el recorrido está
en [`docs/end-to-end-testing.md`](end-to-end-testing.md).

## Antes de empezar: tres ideas

1. **stdout lleva eventos; stderr lleva todo lo demás.** La sesión entera vive en
   stderr y en texto plano: el banner `watching <url> · backfill <n>`, la línea
   `connected` de la primera conexión, los avisos de reconexión, la línea `stopped`
   de la salida y los errores. Si se mezclan los dos, no se puede distinguir un evento
   de un aviso, y `feed watch | jq` deja de funcionar.
2. **El CLI no decide qué es crítico.** El relay ya filtró: si un evento llegó al
   stream, es crítico. Lo que el CLI filtra es *para quién*, porque el relay hace
   broadcast y manda todo a todos (ADR-0001).
3. **El stream es en vivo y no repite.** Si se conecta después de que el evento se
   publicó, no aparece. Para eso está `feed history` —hoy solo en su forma `--json`—.

## Paso 0 — Compilar

```bash
cd client
go build -o feed ./cmd/feed
```

En Windows el binario es `feed.exe` y se invoca `.\feed.exe`; los comandos de abajo
usan `./feed` y funcionan igual en bash, zsh y PowerShell.

Para que `--version` diga algo distinto de `dev`, hay que compilar como se compila un
binario distribuido:

```bash
go build -ldflags "-X main.version=v0.1.0" -o feed ./cmd/feed
```

No hace falta Node ni el relay para los pasos 1 y 2.

## Paso 1 — La versión

```bash
./feed --version
```

```text
v0.1.0
```

Sale con `0` y no escribe nada en stderr. La versión entra por `-ldflags`, que es el
mismo mecanismo que va a usar el binario distribuido (ticket 08): si aparece `dev`, el
`-X` no llegó y se está mirando un build de desarrollo.

## Paso 2 — Uso y códigos de salida

| Comando | Salida | stdout | stderr |
| --- | --- | --- | --- |
| `./feed` | `2` | vacío | el uso completo |
| `./feed bogus` | `2` | vacío | `feed: unknown command "bogus"` y el uso |
| `./feed watch --relay ://bad` | `1` | vacío | `watching ://bad/stream · backfill 10`, `parse "://bad/stream": missing protocol scheme` y `stopped · no events` |
| `./feed watch --notify loud` | `2` | vacío | `feed watch: --notify "loud" is not one of off, bell, osc or auto` y el uso |
| `./feed history --relay http://127.0.0.1:1 --json` | `1` | vacío | `history: Get "…": … connection refused` |
| `./feed history --relay http://127.0.0.1:1 --json --group-by-repo` | `2` | vacío | `history: --json and --group-by-repo cannot be combined: grouping is presentation, and raw output has none` |

Dos cosas que esta tabla enseña y conviene mirar de cerca:

- **Una URL inusable es fatal, no reintentable.** `://bad` sale con `1` y sin una
  sola línea de `reconnecting`. Un relay apagado, en cambio, se reintenta para
  siempre: esa diferencia es deliberada. Aun así la sesión cierra con su línea de
  cuenta —aquí `stopped · no events`, porque no se mostró nada—: no hay camino de
  salida del `watch` que se despidan en silencio.
- **El conflicto de flags se detecta sin tocar la red.** El último caso no hace
  ningún request: es un error de uso, no del relay.

Para ver el código de salida: en bash `echo $?` después del comando; en PowerShell
`$LASTEXITCODE`.

## Paso 3 — Levantar el relay

Los pasos 4 a 11 necesitan un relay vivo. El recorrido completo está en
[`docs/manual-testing.md`](manual-testing.md#paso-1--levantar-el-servidor); en corto:

```powershell
$env:GITHUB_WEBHOOK_SECRET = "un-secreto-largo-de-prueba"
bun run start
```

```bash
GITHUB_WEBHOOK_SECRET=un-secreto-largo-de-prueba bun run start
```

El relay escucha en `http://localhost:3000` por defecto. Si se usa otro puerto, hay que
pasarlo también al CLI con `--relay`.

## Paso 4 — Ver un evento en vivo

En una terminal:

```bash
./feed watch --relay http://localhost:3000 --no-color
```

En otra, mandar el webhook de un merge a `main` (está completo, con la firma, en
[`manual-testing.md`](manual-testing.md#paso-3--mandar-un-webhook-firmado)):

```powershell
$secret = "un-secreto-largo-de-prueba"
$body = '{"action":"closed","sender":{"login":"maria.perez"},"repository":{"full_name":"AG2904/github-activity-feed"},"pull_request":{"title":"Fix memory leak in parser component","merged":true,"merged_at":"2026-10-16T12:00:00Z","html_url":"https://github.com/AG2904/github-activity-feed/pull/42","base":{"ref":"main"},"head":{"ref":"fix/memory-leak"},"labels":[{"name":"bug"}]}}'

$h = New-Object System.Security.Cryptography.HMACSHA256
$h.Key = [Text.Encoding]::UTF8.GetBytes($secret)
$sig = 'sha256=' + (($h.ComputeHash([Text.Encoding]::UTF8.GetBytes($body)) | ForEach-Object { $_.ToString('x2') }) -join '')

Invoke-WebRequest -Uri http://localhost:3000/ -Method Post -UseBasicParsing `
  -Headers @{ 'X-Hub-Signature-256' = $sig; 'X-GitHub-Event' = 'pull_request'; 'X-GitHub-Delivery' = 'cli-1'; 'Content-Type' = 'application/json' } `
  -Body $body
```

La terminal del CLI muestra, en stdout:

```text
maria.perez merged fix/memory-leak into main
  [bug] Fix memory leak in parser component
  AG2904/github-activity-feed · 2h ago
  https://github.com/AG2904/github-activity-feed/pull/42
```

La frase nombra la rama de origen que trae el evento (`head.ref` en el webhook). Una
fila guardada antes de que existiera el campo, o un payload sin `head.ref` usable,
mantiene `maria.perez merged into main`: la rama es suplementaria y nunca hace perder
el evento (ADR-0013).

Y en stderr, desde el arranque:

```text
watching http://localhost:3000/stream · backfill 10
connected · waiting for events
```

El banner nombra qué se mira y con qué filtros —` · user <login>` y
` · repo <owner/name>` se agregan en ese orden cuando los flags están puestos— y el
backfill que va a intentar. `connected` es la única línea afirmativa de la sesión:
cuenta la historia que imprimió el backfill (`connected · <n> events from history`)
o dice que no había ninguna. Al terminar con `Ctrl-C`, la sesión cierra con una
línea de cuenta, por ejemplo `stopped · 1 events · 1 merged · 0 assigned`.

Detalles que importan: una tarjeta son tres líneas —la frase, el título y el
contexto— más una cuarta con la URL cuando no hay hyperlink, que es el caso de un pipe
o de `--no-color`. Las etiquetas del evento van **al frente del título**, entre
corchetes y con un espacio antes del texto: `[bug] Fix memory leak…` es la razón antes
que el qué, y una tarjeta sin etiquetas arranca directo con el título. El contexto se
queda con el repositorio y el tiempo. `2h ago` es **relativo al momento de imprimir**,
no al `merged_at`. En una terminal con color, las etiquetas van en magenta y el
título es el link y la línea de la URL desaparece. Las tres líneas de la sesión
—banner, `connected` y `stopped`— van a stderr y nunca llevan color ni escape: la
narración es de stderr y el texto plano es una decisión, no un descuido.

## Paso 5 — `--json`: el contrato crudo

```bash
./feed watch --relay http://localhost:3000 --json
```

Cada evento sale como **una línea JSON idéntica al payload del relay**, sin
reformatear. Para probar que no re-serializa, mandar un evento cuyo `subject` tenga un
`&`:

```text
{"type":"pr.merged","repository":"AG2904/github-activity-feed","branch":"fix/memory-leak","actor":"maria.perez","subject":"Fix parser & renderer",…}
```

`branch` viaja en el payload porque lo puso el relay, no el CLI: una fila vieja manda
`"branch":null`. El CLI sigue entregando los bytes tal cual, así que si la clave
aparece reordenada o re-tipada, alguien re-serializó.

El `&` tiene que seguir siendo `&`. Si aparece `\u0026`, alguien pasó el payload por
`encoding/json` y rompió el contrato.

## Paso 6 — Los filtros locales

Con `--user` y `--repo` el CLI descarta eventos **después** de recibirlos; el relay
sigue mandando todo.

| Caso | Comando | Qué esperar |
| --- | --- | --- |
| actor | `./feed watch --user maria.perez` | solo los eventos donde maria es `actor` |
| assignee | `./feed watch --user tomas.ferreira` | solo la asignación donde tomas es `assignee` |
| nadie | `./feed watch --user nadie` | nada, y el stream sigue abierto |
| mayúsculas | `./feed watch --user Maria.Perez` | **nada**: la comparación es exacta y sensible a mayúsculas |
| repositorio | `./feed watch --repo AG2904/github-activity-feed` | solo los eventos de ese repo |
| otro repo | `./feed watch --repo other/repo` | nada |
| combinados | `./feed watch --user lucia.gomez --repo other/repo` | los dos filtros son un AND |

El caso del assignee es el que más se olvida: `--user` significa **involucramiento**,
actor *o* assignee, la misma regla que `/history?user=` del relay. Si las dos reglas
divergieran, `feed watch --user` y el historial contestarían cosas distintas sobre la
misma persona.

## Paso 7 — Lo que se descarta

Un frame que no es un evento —`id:`, `event:`, `retry:`, un comentario de heartbeat,
un JSON roto— se ignora y el CLI sigue leyendo. Contra el relay real no se puede
provocar eso, porque el relay no manda basura: ese caso lo cubre la suite, en
`TestWatchDiscardsFramesItCannotUseAndKeepsReading`, con un relay falso que mezcla
frames válidos y basura y después exige que lleguen exactamente los dos válidos.

Lo que sí se puede ver a mano es la otra mitad de la regla: un frame basura **no corta
la conexión**. Si el siguiente evento llega, se imprime.

## Paso 8 — El relay se cae y vuelve

Con el `watch` corriendo, matar el relay (`Ctrl-C` en su terminal). El CLI no muere:

```text
watch: reconnecting in 1.223085495s: read tcp …: An existing connection was forcibly closed by the remote host.
watch: reconnecting in 2.042726645s: Get "http://localhost:3000/stream": … connection refused
watch: reconnecting in 4.783724298s: …
watch: reconnecting in 8.827214592s: …
```

Los delays son la escalera de backoff: un segundo, dos, cuatro, ocho…, con un jitter
de hasta un cuarto del paso, y un techo de treinta segundos. Al levantar el relay de
nuevo, en la siguiente ventana aparece:

```text
watch: reconnected
```

Una reconexión **no** repite la línea `connected`: esa línea es de la primera
conexión y solo de esa. Lo que sí aparece son los eventos nuevos que se manden.

Mandar otro webhook: se imprime. Los eventos que pasaron mientras estaba desconectado
**no** se reproducen —el stream no guarda historia—, y el CLI tampoco manda
`Last-Event-ID`: el contador `id:` de Nest arranca en cero en cada conexión y no es
una posición de reanudación (ADR-0007). Los eventos perdidos se recuperan con
`feed history`.

**El reset del backoff** es el otro comportamiento: si el relay entregó al menos un
evento válido, la escalera vuelve a un segundo. Si se mata el relay justo después de
un evento, el próximo `reconnecting in` va a volver a ~1 s.

## Paso 9 — El silencio: no esperes cinco minutos

`idleReader` declara muerta una conexión que no entrega ni un byte en cinco minutos.
Esperar cinco minutos a mano es absurdo, así que el binario tiene una costura de
test: `idleTimeoutSetting` se inyecta por `-ldflags` y no es una flag pública.

Compilar una copia con dos segundos de timeout:

```bash
cd client
go build -trimpath \
  -ldflags "-X github.com/AG2904/github-activity-feed/client/internal/cli.idleTimeoutSetting=2s" \
  -o feed-idle ./cmd/feed
```

Levantar un relay que acepte la conexión y no escriba nada:

```js
// silent-relay.js — acepta /stream y nunca escribe un byte.
const http = require('http');
http.createServer((req, res) => {
  res.writeHead(200, { 'Content-Type': 'text/event-stream' });
  res.flushHeaders();
}).listen(4100);
```

```bash
node silent-relay.js
./feed-idle watch --relay http://localhost:4100
```

```text
watch: reconnecting in 1.058510306s: no bytes for 2s
watch: reconnected
watch: reconnecting in 2.039285589s: no bytes for 2s
watch: reconnected
```

La razón se nombra: `no bytes for 2s`. Con el binario normal diría `no bytes for
5m0s`, y ese caso es justamente el que el heartbeat del relay evita: un evento o un
comentario cada quince segundos reinicia el timer. Para verlo, hay que dejar un `watch`
contra el relay real veinte segundos sin mandar nada: no aparece ninguna línea nueva y
el stream sigue siendo el mismo.

## Paso 10 — El historial

```bash
./feed history --relay http://localhost:3000 --json > history.json
```

El archivo es **el body de `/history`, byte por byte**. Comparar:

```powershell
(Invoke-WebRequest http://localhost:3000/history -UseBasicParsing).Content
```

El orden es `id DESC` —lo más nuevo primero— y no hay paginación.

El CLI hace el mismo pedido y filtra localmente. Lo que conviene saber al probarlo a
mano:

- **`./feed history` sin `--json` muestra el historial**, newest first, con la misma
  tarjeta que el vivo. Sale con `0`.
- **`--group-by-repo` agrupa** por repositorio en orden alfabético, y deja al final,
  sin encabezado, las filas sin repositorio.
- **`--user` y `--repo` filtran localmente**, con la misma regla que `watch`: un
  `--user` que no es actor ni assignee no aparece en el reporte.

## Paso 11 — El color

```bash
./feed watch --relay http://localhost:3000 --no-color
NO_COLOR=1 ./feed watch --relay http://localhost:3000
./feed watch --relay http://localhost:3000 | cat
```

Los tres casos tienen que imprimir texto plano, sin un solo `\x1b`. La regla es una
sola: hay color solo si stdout es un terminal de verdad, no lo apagó `--no-color` y no
lo apagó `NO_COLOR`. Un pipe nunca tiene color, y ése es el motivo por el que
`feed watch | jq` es seguro.

El color codifica **roles**, no decoración:

| Elemento | Color | Por qué |
| --- | --- | --- |
| actor y assignee | cian | las dos personas de la frase |
| `merged` y `main` | verde | integración: algo llegó a `main` |
| `assigned` | amarillo | atención: trabajo nuevo |
| `into` / `to` | gris | conector, no información |
| título | bold + hyperlink OSC 8 | el contenido |
| rama | azul | la ubicación que importa: lo que llegó |
| repositorio | gris | contexto, el mismo rol que el tiempo |
| etiquetas | magenta | la razón de la interrupción; cálida sin la alarma del rojo |
| `·` y el tiempo | gris | contexto |

El gris es *bright black* (`90`), no *faint* (`2`): conhost con VT ignora el atributo
*faint*, así que el contexto perdería su énfasis justo en la consola que la paleta toma
como límite.

Qué se puede verificar y qué no: la suite corre con stdout en un pipe, así que no puede
afirmar los tonos. Sí puede afirmar la ausencia de escapes, y de dos maneras: hay casos
que los buscan explícitamente, y los fixtures sin color comparan la salida exacta, así
que cualquier `\x1b` filtrado los rompe. La presencia y los matices se miran a mano:
`./feed watch --relay http://localhost:3000` y comparar contra la tabla. Hacerlo en dos
consolas, porque cada tema define los RGB concretos y el rol es lo único que el binario
elige: **Windows Terminal** y un **conhost con VT** —una consola clásica con
`ENABLE_VIRTUAL_TERMINAL_PROCESSING` habilitado—. Si en alguna de las dos un rol se
pierde o el texto queda ilegible, el problema es la ranura, no el tema.

En Windows, además, el color exige que la consola acepte secuencias ANSI: el binario
prende `ENABLE_VIRTUAL_TERMINAL_PROCESSING`; si la consola lo rechaza, no emite escapes
en vez de imprimir basura.

El reporte agrupado muestra el encabezado del repositorio en azul bold, porque es la única
estructura que tiene el documento. No contradice el gris del repositorio en la tarjeta:
ahí el repositorio es contexto, y en el encabezado el azul —el rol de ubicación que
lleva la rama— es estructura, la única línea que organiza el reporte.

## Paso 12 — Ctrl-C

`Ctrl-C` cancela el contexto y el proceso sale con `0`: no es un error, es la forma
normal de terminar un watch. Antes de irse, la sesión escribe en stderr su línea de
cuenta —`stopped · <n> events · <k> merged · <l> assigned` si se mostró algo,
`stopped · no events` si no—, y los conteos son de eventos **mostrados**, filtro
incluido: un evento que el filtro descartó tampoco cuenta. Un segundo `Ctrl-C` mata
igual un run colgado, porque el manejador se restaura apenas se cancela el contexto.
La suite no automatiza el `Ctrl-C` apretado a mano en la terminal —en Windows no hay
forma portable de mandárselo a un hijo, así que este paso se verifica a mano—, pero sí
automatiza el camino que deja: en Unix manda `os.Interrupt` al proceso y el contexto
cancelado escribe la misma línea de cuenta; en Windows ese camino llega por el stdout
cerrado. Los caminos de salida automatizados —una URL inusable, un stdout cerrado y el
contexto cancelado— están en `TestWatchSaysStoppedWhenItLeavesThroughAFatalError` y
`TestWatchSaysStoppedWithTheCountsItShowed`.

## Paso 13 — La señal: `--notify`

El feed sigue siendo el mismo; `--notify` decide si además algo suena fuera de la
terminal. Los cuatro valores son `off`, `bell`, `osc` y `auto`, y `bell` es el
default: sin flag, cada tarjeta mostrada hace sonar la campana, que no lleva ni un
byte del evento. Para que no suene, se pide: `--notify off`.

```bash
./feed watch --relay http://localhost:3000 --notify bell
```

Con un evento vivo, la terminal suena una vez por tarjeta mostrada. El bell va al
dispositivo de consola —`CONOUT$` en Windows, `/dev/tty` en el resto—, no a los
flujos, así que se puede comprobar que no ensucia el contrato:

```bash
./feed watch --relay http://localhost:3000 --notify bell > out.txt 2> err.txt
```

`out.txt` y `err.txt` quedan **byte por byte iguales** a los de la misma corrida
con `--notify=off`: la tarjeta, el banner y la cuenta no cambian. La única
diferencia es un byte que va al dispositivo de consola y que no está en los
archivos. Con el default en `bell`, la comparación silenciosa es la que usa `off`
como referencia: dos corridas que las dos suenan no prueban nada.

Lo que la señal respeta, y conviene probar a mano porque la suite no puede ver la
consola:

| Caso | Cómo | Qué esperar |
| --- | --- | --- |
| ningún flag, pidiendo un bell | `./feed watch --relay http://localhost:3000` y mandar un merge | una campana por tarjeta mostrada, y nada más: stdout y stderr quedan idénticos |
| silenciarla | `--notify off` en las mismas condiciones | ninguna señal, igual que antes de esta decisión |
| el backfill no rinde | `--backfill 10 --notify bell` sobre un historial con eventos | las diez tarjetas se imprimen en silencio; el bell llega recién con el primer evento vivo |
| `feed history` no rinde | `./feed history --relay http://localhost:3000` | ninguna señal, con o sin `--notify` (el flag ni siquiera existe ahí) |
| un evento filtrado no rinde | `--user nadie --notify bell` y mandar un merge | ni tarjeta ni bell: la regla es "mostrado", no "recibido" |
| sin consola no hay señal | correr el watch desde un servicio o con la salida a un archivo y sin terminal | el watch funciona igual; la señal simplemente no tiene dónde escribir |
| `osc` en una terminal soportada | `--notify osc` en una terminal de las de abajo y mandar un merge | una notificación del sistema por tarjeta mostrada; en una terminal sin soporte, nada aparece y el watch sigue |
| `auto` en una terminal identificada | `--notify auto` en kitty, iTerm2, WezTerm, Ghostty o Windows Terminal | el mismo frame que `osc` |
| `auto` sin terminal identificada | `--notify auto` en GNOME Terminal, Alacritty o Terminal.app | el bell, como si se hubiera pedido `bell` |

`osc` escribe un frame —una notificación— por evento mostrado del vivo, con el
protocolo que la terminal publica: `OSC 9` para iTerm2, Ghostty y WezTerm, `OSC 777`
para Windows Terminal y `OSC 99` para kitty. No consulta la terminal ni escribe
nada para averiguarlo. Si el entorno no la identifica, usa `OSC 9`, la secuencia
más extendida: una terminal que no la entiende no muestra nada y el watch sigue
igual. El texto es la misma frase de la tarjeta, más el asunto y el repositorio;
la URL no viaja. La razón completa está en ADR-0017.

`auto` es la misma decisión, sin saber qué terminal tenés: usa el frame cuando el
entorno identifica una de las terminales de la tabla y el bell cuando no. Tampoco
pregunta nada.

> El chequeo visual está hecho para `OSC 777`: el 9 de diciembre de 2026, en
> Windows Terminal Preview 1.26.3133.0 con `compatibility.allowOSC777: true`, una
> notificación del sistema por tarjeta mostrada. El banner se ve unos segundos y
> después queda en el centro de notificaciones: eso es Windows, no el cliente. El
> toast del bell (`bellStyle: "notification"`) se verificó en la misma Preview y con
> el mismo método: el cartel aparece, sin el texto del evento. Falta sólo la fila del
> bell audible, que no tiene nada que observar más allá del sonido. La forma del frame
> sí está fijada por los tests unitarios de `internal/notify`.

### Qué terminal entiende qué

Windows Terminal 1.26 agregó **dos caminos independientes** para notificar: la
secuencia `OSC 777` y el bell convertido en un toast del sistema. Cada uno tiene su
propio ajuste y ninguno necesita al otro. Los dos están apagados por defecto, y en una
versión de Windows Terminal anterior a la 1.26 no existe ninguno: `osc` y `auto`
quedan en silencio y `bell` es la única señal. Los release notes de la 1.26 los
anuncian juntos
([v1.26.2734.0](https://github.com/microsoft/terminal/discussions/20759)).

| Terminal | Secuencia | Qué hace falta |
| --- | --- | --- |
| Windows Terminal 1.26+ | `OSC 777` | `profiles.defaults."compatibility.allowOSC777": true`; apagado por defecto. Sin eso la secuencia se descarta y **no hay campanada de respaldo**: `osc` y `auto` quedan en silencio, porque el cliente ya eligió el frame por vos. La señal que sí llega es `--notify bell`, con el estilo que tengas elegido |
| Windows Terminal 1.26+ | bell → toast | `profiles.defaults."bellStyle": "notification"`; no necesita `allowOSC777` y no es el valor por defecto. El bell es un solo byte: el toast no lleva el texto del evento |
| Windows Terminal <1.26 | — | ninguno de los dos existe: `osc` y `auto` no muestran nada y `bell` es la única señal |
| Ghostty | `OSC 9` | entiende la secuencia sin configuración; su propio switch decide si muestra la notificación |
| iTerm2 | `OSC 9` | lo mismo: la secuencia entra sin configurar, su switch decide |
| WezTerm | `OSC 9` | sin configuración |
| kitty | `OSC 99` | sin configuración |
| GNOME Terminal | — | cae al bell |
| Alacritty | — | cae al bell |
| Terminal.app (macOS) | — | cae al bell |

En Windows Terminal, el bell solo se ve si `bellStyle` no lo apaga. Hasta la 1.25 los
valores son `audible`, `window`, `taskbar`, `all` y `none`; desde la 1.26 se suma
`notification`, que muestra un toast del sistema. En `settings.json`:

```json
"profiles": { "defaults": { "bellStyle": "all" } }
```

```json
"profiles": { "defaults": { "bellStyle": "notification" } }
```

`audible` suena, `window` parpadea, `taskbar` destaca la barra, `all` hace todo,
`notification` muestra un toast y `none` lo apaga: `none` es el falso negativo número
uno. El toast de `notification` no lleva texto del evento —el bell es un solo byte—,
así que no hay nada que inyectar. Según la implementación de la 1.26 (PR #20012) la
notificación se suprime mientras la ventana tiene el foco: conviene confirmarlo en la
pasada a mano antes de tomarlo como hecho. En la terminal integrada de VS Code el
equivalente es `terminal.integrated.enableBell`.

Dentro de tmux la secuencia **no pasa** por defecto: el multiplexor la filtra. El
cliente no envuelve el frame en un escape de passthrough ni toca tu configuración.
Si la querés dentro de tmux, `allow-passthrough on` la deja pasar en el panel
visible, y `all` suma además los paneles que no estás mirando
([options-table.c](https://raw.githubusercontent.com/tmux/tmux/master/options-table.c)):
la opción más chica suele ser la que querés. Si no, usá `--notify bell`.

Ninguno de estos ajustes —`allowOSC777`, `bellStyle`, el switch de Ghostty o el
passthrough de tmux— lo toca el cliente: son tuyos.

Un valor que no existe es un error de uso, no un watch silencioso:
`./feed watch --notify loud` sale con `2` y nombra los cuatro aceptados.

## Matriz de casos por ticket

| Ticket | Caso | Paso | Automatizado |
| --- | --- | --- | --- |
| 01 — arrancar y llegar al relay | banner, precedencia `--relay` > `$RELAY_URL` > default | 3, 4 | sí |
| 01 — arrancar y llegar al relay | URL inusable es fatal | 2 | sí |
| 02 - mostrar los eventos en vivo | merge y asignación como tarjetas | 4 | sí |
| 02 - mostrar los eventos en vivo | sin color en un pipe | 11 | sí |
| 03 — el contrato crudo | `--json` byte por byte, sin `\u0026` | 5 | sí |
| 03 — el contrato crudo | basura descartada sin cortar el stream | 7 | sí |
| 04 — la conexión se sostiene | reintento indefinido y backoff creciente | 8 | sí |
| 04 — la conexión se sostiene | reset del backoff tras un evento | 8 | sí |
| 04 — la conexión se sostiene | `no bytes` y reapertura | 9 | sí |
| 04 — la conexión se sostiene | el heartbeat mantiene vivo el stream | 9 | sí |
| 05 — filtrar para sí | actor, assignee, repo, AND, mayúsculas | 6 | sí |
| rama — el merge nombra su rama | la tarjeta dice `merged <rama> into main`, o vuelve a `merged into main` si es `null` | 4, 5 | sí |
| notificaciones — la señal | el flag, sus cuatro valores y el rechazo de un valor desconocido | 2, 13 | sí (el rechazo y la aceptación) |
| notificaciones — la señal | `--notify` no agrega un byte a stdout ni a stderr | 13 | sí |
| notificaciones - la señal | el bell por evento mostrado, y el silencio del backfill, del historial y de lo filtrado | 13 | a mano (la consola no se ve desde un pipe) |
| notificaciones - la señal | el frame `osc` por evento mostrado, y `auto` eligiendo entre frame y bell | 13 | parcial (la forma y la elección en `internal/notify`; el efecto visual a mano) |
| 06 — la primera conexión no es una pantalla en blanco | — | — | **pendiente** |
| 07 — el historial responde | — | — | **pendiente** |
| 08 — distribuir el binario | `--version` inyectada | 1 | parcial (solo la inyección) |

## Problemas frecuentes

| Síntoma | Causa |
| --- | --- |
| `feed: command not found` | el binario no está en `PATH`: usar `./feed` (o `.\feed.exe`) |
| `go run` devuelve siempre `1` | `go run` no propaga el código del binario y agrega `exit status N`; compilar y ejecutar el binario |
| `watch` no imprime el evento que se acaba de mandar | se conectó después: el stream no repite. Mandar otro, o mirar `/history` |
| nada llega y el relay está arriba | otro puerto: mirar el banner `watching <url>/stream` |
| stderr lleno de `At line:… CategoryInfo…` | PowerShell 5.1 decora el stderr de ejecutables nativos; el texto del CLI está ahí, con basura alrededor |
| `401` al mandar el webhook | la firma no corresponde al body exacto, o el secreto no es el del relay |
| el reloj dice `just now` para un evento viejo | `when` en el futuro o el evento recién guardado; el tiempo es relativo a `now` |

## Limpieza

`Ctrl-C` cierra el watch y el relay. El historial queda en `relay.db` (o en
`DATABASE_PATH`); para empezar de cero, borrarlo con el relay apagado. El binario
`feed` y `feed-idle` son artefactos locales: están en `.gitignore`.
