# Ticket 05 - The bell can become a toast

## Resumen

Windows Terminal 1.26 agregó dos caminos independientes para notificar: la secuencia
`OSC 777` y el bell convertido en un toast del sistema. Hasta este ticket, la tabla de
capacidades por terminal solo nombraba los estilos de `bellStyle`
(`all`/`audible`/`window`/`taskbar`), así que un lector con una 1.26 de fábrica
concluía que `osc` era silencioso y no se enteraba de que `bell` puede mostrar un
toast: el único toast que un usuario de terminal estándar consigue sin más
configuración que un ajuste. El ticket documenta el segundo camino, separa las dos
vías con sus ajustes exactos y deja de insinuar que una Windows Terminal sin
configurar no puede notificar en absoluto.

Es un cambio exclusivamente de documentación: no toca código, flags, códigos de salida
ni el contrato de los flujos, y el cliente sigue sin leer ni escribir la configuración
de la terminal. La implementación quedó en `66e3bc3`. Queda un criterio sin cerrar: el
chequeo visual del toast en una máquina concreta.

## Cambios Realizados

### `docs/cli-testing.md` — Paso 13, "Qué terminal entiende qué" (líneas 437-449)

- La sección abre nombrando los **dos caminos independientes** de la 1.26 —la secuencia
  `OSC 777` y el bell convertido en toast—, aclara que cada uno tiene su propio ajuste,
  que **ninguno necesita al otro** y que **los dos están apagados por defecto**
  (líneas 437-440).
- Los release notes que anuncian los dos juntos se citan ahí mismo, con enlace a
  `v1.26.2734.0` (líneas 441-443).
- La tabla se parte en filas separadas por camino:
  - `Windows Terminal 1.26+` / `OSC 777` / `profiles.defaults."compatibility.allowOSC777": true`;
    apagado por defecto, así que sin eso la secuencia se descarta y queda solo el bell
    con el estilo elegido (línea 447).
  - `Windows Terminal 1.26+` / bell → toast / `profiles.defaults."bellStyle": "notification"`;
    **no necesita `allowOSC777`**, no es el valor por defecto, y el bell es un solo byte,
    así que el toast no lleva el texto del evento (línea 448).
  - `Windows Terminal <1.26`: ninguno de los dos existe; `osc` y `auto` no muestran nada
    y `bell` es la única señal (línea 449).

### `docs/cli-testing.md` — la sección de `bellStyle` (líneas 458-475)

- Los valores hasta la 1.25 son `audible`, `window`, `taskbar`, `all` y `none`; desde la
  1.26 se suma `notification` (líneas 458-460).
- Dos bloques JSON con la forma exacta en `settings.json`: `"bellStyle": "all"`
  (línea 463) y `"bellStyle": "notification"` (línea 467), el valor nuevo al lado de
  los que ya estaban documentados.
- Qué hace cada valor, con `none` señalado como el falso negativo número uno
  (líneas 469-471).
- El argumento de seguridad del camino nuevo: el toast no lleva texto del evento porque
  el bell es un solo byte, así que no hay nada que inyectar (líneas 472-473).
- El cierre de la sección deja claro que **ninguno de estos ajustes** —`allowOSC777`,
  `bellStyle`, el switch de Ghostty, el passthrough de tmux— lo toca el cliente: son del
  usuario (líneas 485-486).

### `docs/cli-testing.md` — la nota de alcance del chequeo visual (líneas 431-433)

La nota que ya acompañaba a las filas de `--notify` sigue declarando que el chequeo
visual queda pendiente de una mano humana que diga qué terminal y qué versión usó, y
que lo que sí está fijado por los tests unitarios de `internal/notify` es la forma del
frame. Es la frase que impide leer la tabla como una afirmación observada.

### `docs/cli-flow.md` — un solo inciso (líneas 139-141)

El ítem 8 de la § 1.1 —la secuencia del terminal— termina remitiendo la tabla de
capacidades a `docs/cli-testing.md` y nombrando los dos caminos de Windows Terminal
1.26: `OSC 777` y el bell convertido en toast. No se agregan filas ni párrafos nuevos:
`cli-flow.md` es el mapa del código y la tabla de terminales no vive ahí.

### Sin cambios de código (`client/internal/notify/`)

El comportamiento que la documentación describe ya estaba en el código de los tickets
anteriores y esta vez no se movió:

- `client/internal/notify/notify.go:150-158` — `Sink.Notify` escribe el bell como un
  único `"\a"` (línea 156): por construcción no hay texto del evento, así que el toast
  del camino `bellStyle: "notification"` no tiene nada que mostrar ni que inyectar.
- `client/internal/notify/frame.go` — `Detect` elige `OSC 777` por `WT_SESSION` y nunca
  consulta la terminal; `Frame` arma la plantilla fija del camino `osc`. El cliente no
  lee, no escribe y no valida `compatibility.allowOSC777` ni `bellStyle`.

## Comportamiento resultante

- Un lector con Windows Terminal 1.26 de fábrica ya no concluye que el cliente es
  silencioso: `--notify bell` (el default) se documenta como **vía de notificación de
  primera clase** en esa terminal, no solo como respaldo audible. Con
  `profiles.defaults."bellStyle": "notification"` cada tarjeta mostrada del vivo
  produce un toast del sistema, sin título ni cuerpo derivados del evento.
- Los dos caminos quedan separados y con su costo explícito: `bellStyle: "notification"`
  no necesita `allowOSC777`; `osc` sí necesita
  `profiles.defaults."compatibility.allowOSC777": true`. Ninguno de los dos está
  prendido por defecto, y en una Windows Terminal anterior a la 1.26 no existe ninguno:
  `osc` y `auto` quedan en silencio y `bell` es la única señal.
- El cliente no toca ninguna configuración de terminal y no cambia una línea de su
  salida: stdout sigue llevando eventos, stderr sigue en texto plano, y la señal sigue
  escribiéndose en el dispositivo de consola.
- **No afirmado como hecho**: que la 1.26 suprima la notificación mientras la ventana
  tiene el foco (PR #20012). Queda escrito como lo que es —una lectura de la
  implementación pendiente de confirmar en la pasada a mano— en
  `docs/cli-testing.md:473-475`.

## Verificación

Cambio de documentación: no hay comportamiento nuevo que una prueba pueda fijar y no
hubo RED/GREEN. La verificación es la de la suite del cliente —que confirma que la
forma del frame y la elección de protocolo siguen como la documentación las
describe— más la lectura de las líneas citadas de `docs/cli-testing.md` y
`docs/cli-flow.md`.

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

### Chequeo a mano — observación del dueño

El único chequeo a mano de este ticket —ver el toast del sistema— **se hizo y pasó**:
el 9 de diciembre de 2026, en **Windows Terminal Preview 1.26.3133.0** con
`bellStyle: "notification"` y la ventana desenfocada, un evento mostrado con el
default `bell` salió como toast en vez de sonar.

La primera pasada no pudo cerrarlo porque la sesión corría sobre **Windows Terminal
1.25.3131.0**, que no implementa ese valor de `bellStyle` —llegó en la 1.26—. Con la
Preview, el mismo binario y el mismo byte mostraron el cartelito. Queda el contraste
que el ticket buscaba: ese BEL suena en una terminal con `bellStyle: "all"` y se
vuelve toast con `bellStyle: "notification"`; el cliente escribe un byte y la
presentación la decide la terminal. El hallazgo de entorno va en el mismo sentido:
dentro de la terminal embebida de otra aplicación el byte sale igual pero esa consola
no lo convierte en sonido; en una Windows Terminal real, sí.

Sigue sin verificarse la supresión de la notificación mientras la ventana tiene el
foco.

El resto de la verificación de este registro es la de la suite del cliente, con la
evidencia citada arriba; estos chequeos manuales no la reemplazan ni la vuelven a
escribir.

## Acceptance Criteria

- ✅ AC1: `docs/cli-testing.md` nombra los dos caminos independientes de Windows Terminal
  con sus ajustes exactos —`OSC 777` con `profiles.defaults."compatibility.allowOSC777": true`
  (línea 447) y bell-a-toast con `profiles.defaults."bellStyle": "notification"` y sin
  `allowOSC777` (línea 448)—, con la exigencia de 1.26+ en la etiqueta de cada fila.
- ✅ AC2: los dos se documentan como **apagados por defecto** (líneas 439-440, 447-448) y
  la tabla dice que en Windows Terminal anterior a la 1.26 no existe ninguno: `osc` y
  `auto` quedan en silencio y `bell` es la única señal (línea 449).
- ✅ AC3: el camino del bell se documenta como **sin texto del evento** por construcción
  —el bell es un solo byte—, así que no hay nada que inyectar (líneas 448 y 472-473);
  el código lo respalda: `notify.go:156` escribe `"\a"` y nada más.
- ✅ AC4: la sección de `bellStyle` muestra el JSON exacto de `notification` (línea 467)
  junto a los valores que ya estaban —`audible`, `window`, `taskbar`, `all`, `none`
  (líneas 458-463, 469-471)—.
- ✅ AC5: el chequeo a mano del toast se hizo el 9 de diciembre de 2026 en **Windows
  Terminal Preview 1.26.3133.0** con `bellStyle: "notification"`: un evento mostrado
  con el default `bell` salió como toast del sistema. La terminal y la versión
  quedaron anotadas acá y en `docs/cli-testing.md`, paso 13. La supresión de la
  notificación mientras la ventana tiene el foco sigue sin verificar: el chequeo se
  hizo con la Preview desenfocada.
- ✅ AC6: `docs/cli-flow.md` gana a lo sumo un inciso —el cierre del ítem 8, líneas
  139-141— y la tabla de capacidades sigue en `docs/cli-testing.md`.
- ✅ AC7: no cambia comportamiento, flag ni contrato de salida; no se toca código. El
  diff de este ticket es documentación, y `client/internal/notify/` quedó como estaba.
- ✅ AC8: los release notes de la 1.26 se citan donde se describen los dos caminos
  (líneas 441-443).
