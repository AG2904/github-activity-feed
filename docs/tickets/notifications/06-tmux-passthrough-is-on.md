# Ticket 06 - tmux passthrough is `on` for a visible pane

## Resumen

La documentación de notificaciones afirmaba que la secuencia solo atraviesa tmux con
`allow-passthrough all`, y que `all` era lo que "apaga el filtrado para todos los
paneles". La tabla de opciones de tmux dice otra cosa: `on` deja pasar el passthrough
en los paneles **visibles** y `all` suma además los **invisibles**. `allow-passthrough`
se agregó con dos niveles justamente para que un usuario pueda habilitarlo en el panel
que está mirando sin cubrir los que no está mirando
([options-table.c](https://raw.githubusercontent.com/tmux/tmux/master/options-table.c)).

El ticket corrige esa explicación en el documento de pruebas manuales del CLI y en
ADR-0017. La decisión no cambia: el cliente sigue sin envolver el frame en un escape de
passthrough y sigue sin leer ni escribir la configuración de tmux del usuario; lo único
que cambia es qué tiene que hacer quien quiera la notificación dentro del multiplexor.
Es un cambio exclusivamente de documentación: no toca código, flags, códigos de salida
ni el contrato de los flujos.

El trabajo entró con la cadena de notificaciones, mergeada en `main` (`b70a524`) con los
PRs #45–#53.

## Cambios Realizados

### `docs/cli-testing.md` — el párrafo de tmux dentro de "Qué terminal entiende qué" (líneas 478-483)

El párrafo ahora abre con la limitación —"Dentro de tmux la secuencia **no pasa** por
defecto: el multiplexor la filtra"— y luego describe los dos niveles con el alcance de
cada uno:

- `allow-passthrough on` deja pasar la secuencia **en el panel visible** (líneas 480-481).
- `all` **suma además los paneles que no estás mirando** (línea 481), en lugar de
  presentarse como el único valor que habilita el passthrough.
- La fuente se cita en el mismo lugar donde se describen los dos niveles
  ([options-table.c](https://raw.githubusercontent.com/tmux/tmux/master/options-table.c),
  línea 482), y la recomendación queda del lado chico: "la opción más chica suele ser la
  que querés" (líneas 482-483).

La decisión se conserva textualmente en el mismo párrafo: el cliente "no envuelve el
frame en un escape de passthrough ni toca tu configuración" (línea 479), y la salida se
mantiene en "Si no, usá `--notify bell`" (línea 483). El cierre de la sección sigue
diciendo que ninguno de estos ajustes —`allowOSC777`, `bellStyle`, el switch de Ghostty
o el passthrough de tmux— lo toca el cliente: son del usuario (líneas 485-486).

### `docs/adr/0017-notifications-are-an-escape-sequence-not-a-process.md` — el párrafo de la opción rechazada (líneas 112-118)

La opción rechazada es la misma —"**Wrap tmux passthrough by default** — rejected"— y
la decisión que registra también:

- "`tmux` drops these sequences unless `allow-passthrough` is set" (línea 112-113).
- "`on` passes them for a visible pane, and `all` adds the invisible ones, so the
  narrower setting is the one a reader probably wants and the client still touches
  neither" (líneas 113-115): el nivel chico es el que el lector probablemente quiere, y
  el cliente no toca ninguno de los dos.
- La respuesta documentada sigue siendo la secuencia y no un ajuste debilitado de la
  terminal; quien la quiera dentro de tmux lo configura por su cuenta, con la fuente
  citada al final del ítem (líneas 115-118).

No se toca el veredicto del ADR ni su argumento de seguridad, y el ADR sigue remitiendo
la nota de tmux a `docs/cli-testing.md` (líneas 138-140).

### `docs/cli-flow.md` y `docs/manual-testing.md` — sin cambios, a propósito

- `docs/cli-flow.md` es el mapa del código: describe el sink (`CONOUT$` en Windows,
  `/dev/tty` en el resto) y el frame, y remite la tabla de capacidades a
  `docs/cli-testing.md` (ítem 8 de la § 1.1). No repite la prosa de tmux, así que no
  había nada que corregir ahí.
- `docs/manual-testing.md` es el recorrido del **relay** y no menciona notificaciones,
  bell ni tmux en ninguna línea; la guía manual del CLI es `docs/cli-testing.md`, como
  el propio documento del relay indica al principio. Ver la nota de discrepancia en
  `## Acceptance Criteria`.

### Sin cambios de código (`client/internal/notify/`)

El comportamiento que la documentación describe ya estaba en el código y esta vez no se
movió. El sink sigue escribiendo en el dispositivo de consola del proceso, no en stdout
ni en stderr: `client/internal/cli/console_windows.go:23-27` abre `CONOUT$` y
`client/internal/cli/console_other.go:20-24` abre `/dev/tty`; sin consola, el escritor es
`nil` y todo es no-op. Como `CONOUT$` es la consola a la que el proceso está atado y no
la ventana que el usuario está mirando, un tmux o una ventana reattachada pueden hacer
que el bell suene en otra consola: por eso el párrafo corregido es una instrucción para
el usuario y no una promesa del cliente.

`client/internal/notify/frame.go` tampoco cambió: `Detect` elige el protocolo solo de lo
que el entorno publica (`KITTY_WINDOW_ID`, `TERM`, `WT_SESSION`, `TERM_PROGRAM`) y
`Frame` arma la plantilla fija. No hay ninguna referencia a tmux ni a `allow-passthrough`
en `client/`: el cliente no envuelve el frame y no consulta la configuración del
multiplexor.

## Comportamiento resultante

- Un lector dentro de tmux ya no lee que `all` es obligatorio: se le dice que `on`
  alcanza para el panel visible y que `all` agrega los paneles invisibles, con la fuente
  al lado. La opción más chica —la que probablemente quiere— deja de quedar escondida
  detrás de la más amplia.
- El ajuste deja de sonar más peligroso de lo que es: `on` no cubre paneles que el
  usuario no está mirando.
- La decisión no se movió: el cliente no envuelve el frame en un escape de passthrough,
  no lee ni escribe `allow-passthrough`, y la recomendación sigue siendo `--notify bell`
  o habilitarlo uno mismo. La línea que cierra la sección sigue diciendo que ninguno de
  los ajustes de terminal los toca el cliente.
- No cambia ninguna salida: stdout sigue llevando eventos, stderr sigue en texto plano y
  la señal sigue escribiéndose en el dispositivo de consola. Ningún flag, código de
  salida ni contrato de flujo se modifica.

## Verificación

Cambio de documentación: no hay comportamiento nuevo que una prueba pueda fijar y no
hubo RED/GREEN. La verificación es la de la suite del cliente —que confirma que el
sink, la detección y la forma del frame siguen como la documentación los describe— más
la lectura con número de línea de los párrafos citados, hecha sobre el árbol actual: el
párrafo de tmux es `docs/cli-testing.md:478-483` y el cierre de la sección
`docs/cli-testing.md:485-486`; el ítem de la opción rechazada es
`docs/adr/0017-notifications-are-an-escape-sequence-not-a-process.md:112-118`.

Ejecutado en `client/`:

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

`golangci-lint` v2.15.0: 0 issues (21/11/2026). CI en `main` (`b70a524`) en verde, con
los PRs #45–#53 mergeados.

## Acceptance Criteria

- ✅ AC1: `docs/cli-testing.md` establece la diferencia: `allow-passthrough on` deja
  pasar la secuencia en un panel **visible** y `all` agrega los **invisibles**
  (líneas 480-482). **Nota de discrepancia:** el ticket dice "the manual testing
  document", y la nota no está en `docs/manual-testing.md` —el recorrido del relay, que
  no menciona notificaciones en ninguna línea— sino en `docs/cli-testing.md`, la guía
  manual del CLI y el documento que el propio ADR nombra como destino de la nota de tmux
  (ADR-0017:138-140). Es la misma desviación de nombre ya registrada en el ticket 04;
  el contenido del criterio está cumplido.
- ✅ AC2: el documento conserva la decisión: el cliente no envuelve el frame en un
  escape de multiplexor y no cambia la configuración de tmux del usuario
  (`docs/cli-testing.md:479`), y la recomendación sigue siendo "usá `--notify bell` o
  habilitá el passthrough vos mismo" (líneas 483 y 485-486).
- ✅ AC3: el párrafo de la opción rechazada de ADR-0017 quedó corregido de la misma
  manera —`on` para un panel visible, `all` suma los invisibles
  (ADR-0017:112-115)— sin cambiar la opción rechazada ("Wrap tmux passthrough by
  default") ni la decisión que registra (el cliente no toca ninguno de los dos niveles
  y la respuesta documentada es la secuencia, líneas 115-118).
- ✅ AC4: la fuente de tmux se cita donde se describen los dos niveles:
  [options-table.c](https://raw.githubusercontent.com/tmux/tmux/master/options-table.c)
  en `docs/cli-testing.md:482` y al final del ítem del ADR en ADR-0017:118.
- ✅ AC5: no cambia comportamiento, flag ni contrato de salida; no se toca código. El
  cambio es de documentación, `client/internal/notify/frame.go` y los dos archivos de
  consola siguen como estaban, y no hay ninguna referencia a tmux ni a
  `allow-passthrough` en `client/`.
