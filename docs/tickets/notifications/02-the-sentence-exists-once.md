# Ticket 02 - La frase existe una sola vez

## Resumen

La tarjeta y la notificación describen el mismo evento con la misma frase. Este ticket
es un prefactor de la feature de notificaciones: separa la frase plana del evento
(`actor merged <branch> into main`, `actor assigned to <assignee>`, `actor closed`,
`actor dismissed as not planned`, y el tipo crudo para lo que no se conoce) de la forma
coloreada, de modo que la campana o el frame OSC no puedan decir algo distinto que la
tarjeta. No cambia ningún byte de lo que hoy lee una persona: la tarjeta con color y sin
color sigue siendo la del commit base, y por eso es el primer ticket de la feature que
se verifica sin consola y sin terminal.

Lo implementado está en `ec41468`, según el propio ticket. La serie de la feature
aterrizó en `main` con CI en verde sobre `b70a524` y los PRs #45–#53 mergeados; el
ticket no adjudica un PR concreto a este corte, así que aquí solo se nombra el commit
que el ticket declara.

Nota de estado: el ticket sigue en `Status: ready-for-human`. Según
`docs/agents/ticket-records.md`, un registro escrito con el trabajo mergeado acompaña a
`Status: done`; no se tocó el ticket porque está fuera de la superficie de esta tarea.

## Cambios Realizados

### `client/internal/render/render.go`

- Aparece `segment{code, text}` (`render.go:83`) y `segments(event)` (`render.go:95`)
  como única fuente de la frase de un evento: un segmento por grupo de palabras con el
  rol de la paleta que le toca. `pr.merged` agrega la rama solo cuando el evento la trae
  con contenido y siempre cierra en `into main`; `issue.assigned` agrega `to <assignee>`
  solo si hay assignee; `issue.closed` es `closed`; `issue.dismissed` lleva el motivo en
  la misma frase (`dismissed`, `as not planned`), porque los dos cierres son noticias
  distintas; cualquier otro tipo cae al valor crudo del tipo, en gris y sin destino.
- `render.Sentence(event)` (`render.go:128`) es la forma plana y exportada: une los
  textos de esos segmentos con un espacio y no contiene ninguna secuencia de escape.
- `Palette.headline` (`render.go:134`) dejó de traducir el tipo por su cuenta: pinta los
  mismos segmentos con `paint`. `joinSegments(parts, paint)` (`render.go:142`) es la
  única diferencia entre las dos formas, así que tampoco pueden divergir en la forma
  (espacios, cantidad de segmentos, orden).
- `title()` y `context()` no se tocaron: la frase es la primera línea de la tarjeta y
  nada más.

### `client/internal/notify/frame.go`

- El título del frame sale de `render.Sentence(event)` (`frame.go:82`) en vez de una
  segunda composición de la frase dentro del paquete de notificaciones. El cuerpo sigue
  siendo asunto y repositorio, y la sanitización del frame (limpieza, `;` a espacio,
  bidi descartado, topes de 64 y 200 runas) se sigue aplicando **encima** de la frase:
  la frase no viaja cruda a la terminal.
- Con eso, la propiedad "una sola frase" queda cerrada en los dos consumidores: la
  tarjeta y la notificación no pueden describir el mismo evento con palabras distintas.

### `client/internal/render/render_test.go`

- `TestSentence` (`render_test.go:67`) fija la frase plana de cada caso derivada solo
  del evento: merge con rama, merge sin rama (cae a `merged into main`), asignación con
  assignee, asignación sin assignee (conserva el verbo), cierre resuelto, despido con su
  motivo, y tipo desconocido degradado a su valor crudo.
- `TestColouredCardEqualsThePlainSentence` (`render_test.go:126`) es el pin del ticket:
  quita del `headline` coloreado solo las secuencias CSI propias de la paleta
  (`stripANSI`, `render_test.go:173`) y exige igualdad exacta con `Sentence`, en seis
  casos — merge con rama, merge sin rama, asignación, cierre resuelto, despido y tipo
  desconocido, que cubren todas las ramas del `switch` de `segments`.
- `TestHeadlineColoursByState` (`render_test.go:18`) sigue fijando los bytes de la forma
  coloreada por rol, así que el prefactor se apoya en la expectativa que ya existía.
- Deuda visible: el comentario de cabecera del archivo sigue diciendo que son los tests
  "de los dos helpers puros" (`Clean` y `relative`), y ya no lo son: el archivo fija
  ahora también `Sentence`, `headline` y la igualdad entre las dos formas. No se corrigió
  en esta tarea porque la superficie autorizada fue únicamente este registro.

### Documentación

- No requirió cambios. `docs/cli-flow.md` (§2.1, "El verbo de la frase sale del tipo:
  `merged [<branch>] into main`, `assigned [to <assignee>]`, `closed`, y `dismissed as
  not planned`") y `docs/cli-testing.md` ("El texto es la misma frase de la tarjeta, más
  el asunto y el repositorio") ya describían el contrato que ahora tiene una sola
  fuente, y siguen siendo ciertos palabra por palabra.

## Comportamiento resultante

- La primera línea de la tarjeta es la misma para los cuatro tipos conocidos y para un
  tipo desconocido, con color y sin color, y ahora se puede obtener como texto plano sin
  pasar por la paleta ni por la terminal.
- Con color, cada palabra conserva su rol: actor en cian, verbo de estado en verde
  (merge) o amarillo (asignación) o blanco (cierre resuelto) o rojo (despido), destino en
  azul, contexto en gris. Sin color, los mismos textos sin un solo escape.
- Un tipo que el cliente no conoce imprime su valor crudo en las dos formas, en vez de
  una línea vacía o de desaparecer.
- La notificación de un evento mostrado lleva exactamente esa frase como título. El
  cuerpo sigue siendo `asunto · repositorio` y la URL no viaja en el frame.
- Ningún flag, ningún código de salida y ningún contrato de flujo cambia: `--notify`
  sigue siendo el de la feature y `history` sigue sin notificar.

## Verificación

```text
gofmt -l .                 (en client/) sin salida
go vet ./...               (en client/) sin salida
go test -count=1 ./...     (en client/) exit 0
  ok  .../internal/activity  2.268s
  ok  .../internal/cli       1.308s
  ok  .../internal/notify    1.198s
  ok  .../internal/render    0.801s
  ok  .../internal/sse       1.398s
  ok  .../client/test       44.604s
golangci-lint v2.15.0      0 issues (21/11/2026)
CI en main (b70a524)       en verde; PRs #45–#53 mergeados
```

Qué sostiene la afirmación de "byte-idéntico al commit base", prueba por prueba:

- **Sin color, extremo a extremo.** Las expectativas del seam de proceso —los bytes que
  el ticket declara idénticos al commit base— pasan con este cambio: `mergedOutput`,
  `assignedOutput`, `closedOutput` y `dismissedOutput` (`client/test/e2e_test.go:1347-1363`),
  consumidas por `TestWatchPaintsAMergedPullRequest`, `TestWatchPaintsTheAssigneeOnAnAssignment`,
  `TestWatchRendersBothClosures`, además de `TestWatchRendersAnAssignmentWithoutAnAssignee`,
  `TestWatchRendersEveryLabel`, `TestWatchStartsLineTwoAtTheTitleWhenTheEventHasNoLabels`,
  `TestWatchRendersALegacyRowWithoutARepository`, `TestWatchRendersAMergeWithoutABranch`
  y `TestRelativeTimeSaysYesterday`. El reporte agrupado conserva las suyas en
  `TestHistoryGroupsByRepository` y `TestHistoryGroupsTheEventsWithoutARepositoryLast`.
  `TestWatchNotificationsLeaveTheStreamsAlone` (`client/test/notify_test.go:72`) cierra el
  costado de la feature: la tarjeta con `--notify=off|bell|osc|auto` es idéntica a la
  tarjeta sin flag, y ningún stream recibe el bell ni el frame.
- **Con color.** La forma coloreada no es observable desde un proceso (`colorEnabled`,
  `client/internal/cli/cli.go:133`, exige que stdout sea una terminal y la suite corre
  sobre pipes), así que se fija a nivel de test unitario:
  `TestColouredCardMatchesTheBaseCommit` (`client/internal/render/render_test.go`) pinta
  la tarjeta completa con `Palette{Color: true}` para seis eventos con reloj fijo —merge
  con rama, merge sin rama, asignación, cierre resuelto, despido y tipo desconocido— y la
  compara byte a byte contra los literales que el commit base `74c20f7` escribía para esos
  mismos eventos, capturados el 2026-12-28 en un worktree de ese commit.
  `TestHeadlineColoursByState` sigue fijando el headline por estado.
- **La frase compartida.** `TestColouredCardEqualsThePlainSentence` ata tarjeta y frase, y
  `TestFrameTextIsTheSentenceAndTheSubject` (`client/internal/notify/frame_test.go:264`)
  fija el título del frame con su propio literal. Las tres expectativas son
  independientes entre sí, así que una deriva en cualquiera de los tres lados falla.

## Acceptance Criteria

- ✅ AC1: cada tipo de evento tiene una frase plana derivada solo del evento —
  `TestSentence` (`client/internal/render/render_test.go:67`) cubre los cuatro tipos
  conocidos y un tipo desconocido.
- ✅ AC2: la tarjeta renderizada es byte-idéntica a la del commit base en todas las
  expectativas existentes, con color y sin color. La mitad **sin color** está probada por
  las expectativas end-to-end nombradas arriba (`mergedOutput` etc. y
  `TestWatchNotificationsLeaveTheStreamsAlone`). La mitad **con color** la fija ahora
  `TestColouredCardMatchesTheBaseCommit` (`client/internal/render/render_test.go`): seis
  tarjetas coloreadas completas con reloj fijo comparadas byte a byte contra los
  literales que el commit base `74c20f7` producía. El límite sigue en pie —nunca habrá caso
  a nivel de proceso, porque `colorEnabled` (`client/internal/cli/cli.go:133`) solo
  habilita escapes cuando stdout es una terminal—, pero la forma coloreada completa
  (título con OSC 8 y línea de contexto) ya no queda sin pin: `TestHeadlineColoursByState`
  la cubre por estado y el golden la cubre entera.
- ✅ AC3: un test fija que la tarjeta coloreada, sin sus escapes, es igual a la frase
  plana, para los cuatro tipos conocidos y para uno desconocido —
  `TestColouredCardEqualsThePlainSentence` (`client/internal/render/render_test.go:126`),
  seis subtests: merge con rama, merge sin rama, asignación, cierre resuelto, despido y
  tipo desconocido (el merge figura dos veces por la rama nula, no porque falte un tipo).
- ✅ AC4: un tipo desconocido degrada a su valor crudo en las dos formas — `TestSentence`
  ("an unknown type degrades to its raw value") para la plana,
  `TestColouredCardEqualsThePlainSentence` ("an unknown type") para la coloreada, y
  `render.Sentence` (`frame.go:82`) para la notificación, que hereda el mismo texto.
- ✅ AC5: no cambia ningún comportamiento, flag ni contrato de salida — la suite completa
  pasa con las expectativas de tarjeta, `--json` y sesión tal como están escritas, y este
  corte no toca la superficie de flags (`TestWatchUsageNamesEveryNotifyMode`,
  `TestWatchRefusesAnUnknownNotifyValue`, `TestWatchAcceptsEveryNotifyMode`).
