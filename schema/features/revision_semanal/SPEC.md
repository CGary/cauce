# Feature: Revisión semanal

| Campo        | Valor |
|--------------|-------|
| id           | `revision_semanal` |
| estado       | `activo` |
| versión spec | `1` |
| superficies  | `server`, `web`, `android` (solo proyecciones, §5) |

## 1. Problema

Mirar cómo me fue y escribirlo es lo que mejora el cumplimiento. Una vez por semana quiero ver qué sonó, qué ignoré, cuánto tardé en responder y cuánto tiempo se fue en reuniones, compararlo con la semana anterior, releer la intención que escribí la semana pasada y escribir una para la que viene.

## 2. Proceso de negocio

1. Una semana va del lunes 00:00 al lunes siguiente 00:00, en hora local. Se nombra por la fecha de su lunes (`AAAA-MM-DD`). Cualquier fecha pedida se lleva al lunes de su semana; sin fecha, es la semana que contiene `now` (→ P1).
2. Un disparo es una ocurrencia de una alarma (`alarma_id`, `programada_para`) que sonó al menos una vez, con la misma lectura que `alarmas` P4 `historial_disparos`: cuándo sonó por primera vez, qué se respondió al final (`hecho`, `pospuesta`, `ignorada` o nada todavía), a los cuántos segundos del último sonido y cuántas veces se pospuso. Un disparo pertenece a la semana en que sonó por primera vez (→ P1).
3. De los disparos de la semana se cuentan: cuántos hubo, cuántos terminaron en **Hecho**, cuántos quedaron **ignorados**, cuántos quedaron **sin respuesta** (nadie respondió, o se pospuso y la posposición no volvió a sonar) y cuántos se **pospusieron** al menos una vez, terminaran como terminaran. Hecho + ignoradas + sin respuesta = disparos (→ P1).
4. El tiempo de respuesta de la semana es la mediana de los segundos de los disparos que terminaron en Hecho. Sin ninguno, no hay mediana (→ P1).
5. Por cada alarma que sonó en la semana se ve su título, su tipo, sus disparos, Hecho, ignoradas y su mediana. Una alarma **pide atención** si en la semana se ignoró al menos dos veces y al menos la mitad de sus disparos fueron ignorados. Primero las que piden atención, luego las más ignoradas (→ P1).
6. Las reuniones que cuentan son las reuniones con hora de mi calendario propio (la misma definición de `calendario_google`: `calendario` ausente o igual a `cuenta`) que siguen vigentes, confirmadas y no rechazadas. Las de todo el día y las de calendarios de colegas no cuentan: suelen ser la misma reunión repetida. Una reunión pertenece al día y a la semana en que empieza (→ P1).
7. De las reuniones de la semana se ve cuántas fueron, cuántos minutos sumaron, cuántos pares se pisaron en el horario y el reparto por día, de lunes a domingo (→ P1).
8. Una reunión que ya pasó sigue contando: el teléfono solo registra `reunion_eliminada_en_origen` para reuniones futuras que desaparecen de Google, nunca para las que simplemente pasaron. Una reunión movida cuenta en su último horario; una eliminada en Google antes de ocurrir no cuenta (→ P1).
9. Junto a la semana se ven los mismos contadores de la semana anterior: disparos, ignoradas, cantidad y minutos de reuniones (→ P1).
10. Revisar una semana es registrar su revisión con una nota: la intención para la semana siguiente (hasta 2000 caracteres; vacía = revisada sin escribir intención). Registrar otra vez la misma semana reemplaza la anterior: manda la de `ts` más nuevo, aunque llegue después una más vieja por sync. No hay borrado (→ P1, P2).
11. Al revisar una semana se ve su propia nota, si ya se registró, y la nota de la semana anterior: la intención contra la cual comparar (→ P1).
12. La lista de revisiones muestra las semanas registradas, la más reciente primero (→ P2).

## 3. Eventos

| Tipo | v | Productor | Campos (además de `id`, `user_id`, `ts`, `device_id`) |
|------|---|-----------|-------------------------------------------------------|
| `revision_semanal_registrada` | 1 | web, cli | `semana: "AAAA-MM-DD"` (el lunes de la semana revisada, fecha local), `nota: string` (0 a 2000 caracteres; vacía = revisada sin intención). Estado completo: gana el último `ts` por semana. |

### Eventos consumidos de otros features

| Tipo | Feature dueño | Para qué |
|------|---------------|----------|
| `alarma_creada` | `alarmas` | título y tipo de la alarma (v2 y v3, estado vigente) |
| `alarma_modificada` | `alarmas` | título y tipo de la alarma (v2 y v3, estado vigente) |
| `alarma_disparada` | `alarmas` | qué sonó y cuándo (2.2) |
| `alarma_atendida` | `alarmas` | qué se respondió y a los cuántos segundos (2.2, 2.3) |
| `reunion_sincronizada` | `calendario_google` | reuniones de la semana; título de las alarmas `gcal:` (2.6) |
| `reunion_eliminada_en_origen` | `calendario_google` | una reunión eliminada en Google no cuenta (2.8) |

## 4. Proyecciones

Convenciones: todo `datetime` de entrada y salida es RFC 3339 en UTC (`...Z`, segundos). La zona local entra como `params.tz` (IANA, obligatoria en P1), igual que `calendario_google` P1 y `alarmas` P1–P2. `now` entra como param, como en toda proyección.

**Semana (2.1).** `lunes(f)` = la fecha `f` menos los días que la separan del lunes anterior o igual (lunes = `f`). `desde` = `lunes` a las 00:00 locales en `tz`; `hasta` = `lunes + 7 días` a las 00:00 locales. Una semana con cambio de horario dura 167 o 169 horas: `hasta` no es `desde + 168 h`. Si las 00:00 no existen ese día (salto de horario a medianoche), se usa el offset previo al salto (RFC 5545, como en `alarmas` y `calendario_google`). Un instante `t` está en la semana si `desde <= t < hasta`.

**Disparos (2.2), la misma lectura que `alarmas` P4.** Se leen `alarma_disparada` v1 y `alarma_atendida` v1. Una ocurrencia es el par (`alarma_id`, `programada_para`, tal cual viene) con al menos un `alarma_disparada`; los `alarma_atendida` de una ocurrencia sin disparo no cuentan.
- `disparada_at`: el menor `ts` de sus `alarma_disparada`. La ocurrencia es de la semana que contiene `disparada_at`.
- `resultado`: la `accion` del último `alarma_atendida` de la ocurrencia por `ts` (empates: el último en la entrada). Es `null` si no tiene ninguno o si hay un `alarma_disparada` con `ts` posterior a ese último.
- `segundos` (solo si `resultado` no es `null`): `ts` de ese último `alarma_atendida` menos el `ts` del último `alarma_disparada`, en segundos enteros truncados.
- `veces_pospuesta`: cantidad de valores distintos de `pospuesta_n` entre sus `alarma_atendida` con `accion: pospuesta`.

**Título y tipo de una alarma.** Para un `alarma_id` propio: `titulo` y `tipo` del estado vigente (último por `ts` entre `alarma_creada` y `alarma_modificada`, v2 y v3; empates: el último en la entrada). Para `gcal:<reunion_id>`: `titulo` del último `reunion_sincronizada` por `ts` con ese `reunion_id` (aunque luego se haya eliminado en origen) y `tipo: "reunion"` siempre (`alarmas` 2.10). Sin estado conocido: `titulo: null`; `tipo: null` salvo en `gcal:`, que es `"reunion"`.

**Reuniones (2.6, 2.8).** Estado vigente de una reunión: el último evento por `ts` entre `reunion_sincronizada` v1 y `reunion_eliminada_en_origen` v1 con ese `reunion_id` (empates: el último en la entrada). Cuenta si el estado vigente es un `reunion_sincronizada` con `estado: confirmada`, `respuesta` distinta de `rechazada`, `todo_el_dia: false`, del calendario propio (`calendario` ausente o igual a `cuenta`) e `inicio` en la semana. Pasar al pasado no la saca. `minutos` de una reunión = `(fin - inicio)` en minutos enteros truncados, `0` si `fin <= inicio`; se suman enteros al día de inicio aunque la reunión cruce la medianoche. El día de una reunión es la fecha local de `inicio` en `tz`.

**Revisiones (2.10).** Se leen `revision_semanal_registrada` v1. La semana de un evento es `lunes(payload.semana)`. Por semana manda el de mayor `ts` (empates: el último en la entrada).

### P1. `resumen_semana`
- **Entrada:** `alarma_creada`, `alarma_modificada`, `alarma_disparada`, `alarma_atendida`, `reunion_sincronizada`, `reunion_eliminada_en_origen`, `revision_semanal_registrada`
- **Params:** `now`, `tz` (obligatoria), `semana` (opcional, `"AAAA-MM-DD"`, cualquier día; se lleva a su lunes; por defecto la fecha local de `now` en `tz`). Una `semana` que no es una fecha válida o una `tz` desconocida es un error (HTTP 400).
- **Salida:**
  ```
  {
    semana: "AAAA-MM-DD", desde: datetime, hasta: datetime, en_curso: bool,
    alarmas: {
      disparos: int, hecho: int, ignoradas: int, sin_respuesta: int, pospuestas: int,
      mediana_segundos: number | null,
      por_alarma: [ { alarma_id, titulo: string | null, tipo: string | null,
                      disparos: int, hecho: int, ignoradas: int,
                      mediana_segundos: number | null, atencion: bool } ]
    },
    reuniones: { cantidad: int, minutos: int, solapes: int,
                 por_dia: [ { fecha: "AAAA-MM-DD", cantidad: int, minutos: int } ] },
    anterior: { disparos: int, ignoradas: int, reuniones_cantidad: int, reuniones_minutos: int },
    nota: { texto: string, registrada_at: datetime } | null,
    nota_anterior: { semana: "AAAA-MM-DD", texto: string, registrada_at: datetime } | null
  }
  ```
- **Reglas:**
  - `semana`, `desde`, `hasta`: la semana pedida (2.1). `en_curso`: `desde <= now < hasta`.
  - `alarmas` (2.2–2.4), sobre las ocurrencias de la semana: `disparos` = cuántas; `hecho` = `resultado: hecho`; `ignoradas` = `resultado: ignorada`; `sin_respuesta` = `resultado` `null` o `pospuesta` (sin respuesta final); `pospuestas` = `veces_pospuesta >= 1`, sea cual sea el resultado. `hecho + ignoradas + sin_respuesta = disparos`.
  - `mediana_segundos`: mediana de `segundos` de las ocurrencias con `resultado: hecho`; con cantidad par, el promedio de los dos del medio (puede tener `.5`); `null` si no hay ninguna.
  - `por_alarma` (2.5): una fila por `alarma_id` con al menos una ocurrencia en la semana, con los mismos conteos y mediana restringidos a esa alarma, y título y tipo según la regla de arriba. `atencion` = `ignoradas >= 2` y `2 × ignoradas >= disparos`. Orden: `atencion` verdadero primero; luego `ignoradas` descendente; luego `titulo` ascendente, con `null` al final; luego `alarma_id` ascendente. Las cadenas se comparan por punto de código, sin locale.
  - `reuniones` (2.6–2.8), sobre las reuniones que cuentan en la semana: `cantidad`, `minutos` (suma), `solapes` = cantidad de pares distintos `{a, b}` con `a.inicio < b.fin` y `b.inicio < a.fin` (dos reuniones seguidas, una termina cuando empieza la otra, no se pisan). `por_dia`: siempre 7 filas, de lunes a domingo, con `fecha` local y la `cantidad` y `minutos` de las reuniones que empiezan ese día.
  - `anterior` (2.9): `disparos`, `ignoradas`, `reuniones_cantidad` y `reuniones_minutos` de la semana `lunes - 7 días`, con las mismas reglas.
  - `nota` (2.10, 2.11): la revisión vigente de la semana pedida, `{ texto: nota, registrada_at: ts }`, o `null`. `nota_anterior`: la de la semana `lunes - 7 días`, con su `semana`, o `null`. Una nota vacía es `{ texto: "" … }`, no `null`.

### P2. `revisiones`
- **Entrada:** `revision_semanal_registrada`
- **Params:** `now` (se acepta y no filtra nada), `limit` (opcional, entero `>= 1`, por defecto 12; por HTTP llega como texto y se acepta igual que un número; otro valor es un error, HTTP 400)
- **Salida:** `[{ semana: "AAAA-MM-DD", nota: string, registrada_at: datetime }]` una por semana registrada (la vigente, regla de revisiones), ordenada por `semana` descendente, a lo sumo `limit` filas.
- **Reglas:** 2.10, 2.12.

## 5. Superficies

### Android
- **Pantallas:** ninguna en v1.
- **Proyecciones:** P1 y P2 se implementan en Kotlin en `:feature:revision_semanal` (solo dominio, sin UI), registradas en el runner de conformidad de `:core:events`, porque ese runner corre todos los fixtures de `schema/features/*` y falla con «unknown projection» si falta una (igual que `alarmas` P4). La app no las muestra.
- **Recepción por sync:** el teléfono recibe `revision_semanal_registrada` en el pull y lo guarda sin interpretarlo. Requisito: el APK tiene que estar compilado con `schema/events/revision_semanal_registrada.v1.json`; la tarea `copyDebugSchemas` lo copia sola a los assets del APK debug. Un APK debug anterior a este schema rechaza la página del pull que traiga el evento y el sync queda trabado en esa página (§8).
- **Widget / notificaciones / servicios en background:** ninguno.
- **Permisos:** ninguno.
- **Al recibir eventos por sync:** nada que re-aplicar: este feature no tiene efectos de dispositivo.

### Server
- **Endpoints:** ninguno fuera del sync genérico y del endpoint genérico de proyecciones: `GET /api/projections/revision_semanal/resumen_semana?tz=<IANA>[&semana=AAAA-MM-DD][&now=...]` y `GET /api/projections/revision_semanal/revisiones[?limit=N]`. Sin `now`, el endpoint inyecta el reloj del servidor. El evento entra por `POST /sync/push`, que lo valida contra su schema (400 si no cumple).
- **Workers:** ninguno.

### Web
La web muestra la misma información que la app (consola de administración).
- **Vistas:** página «Revisión semanal» en `web/src/features/revision_semanal/`. Pide P1 con `tz` = zona IANA del navegador, sin `now`, y con `semana` cuando el usuario navega. Muestra: el rango de la semana (`desde`–`hasta` en hora local) y si está en curso; los conteos de alarmas con la mediana en segundos y la comparación con `anterior`; la tabla `por_alarma` destacando las que tienen `atencion`; las reuniones (cantidad, horas, solapes y las 7 barras de `por_dia`) contra `anterior`; la intención de la semana anterior (`nota_anterior`, o un texto que diga que no hubo); botones «Semana anterior» / «Semana siguiente» que piden P1 con `semana` = `semana` ± 7 días (aritmética de fechas, no lógica de proyección). Opcional: la lista de revisiones (P2) para saltar a una semana.
- **Acciones de admin:** un `textarea` con la nota de la semana (precargado con `nota.texto` si ya existe), contador de caracteres y tope de 2000, y «Guardar revisión», que construye `revision_semanal_registrada` `{ semana: <semana de P1>, nota }` con el cliente de push compartido (`web/src/core/`, `device_id: "web"`, id UUID v7, `ts` del navegador), lo empuja por `POST /sync/push` y vuelve a pedir P1 (y P2 si está visible). Guardar otra vez reemplaza (2.10). No hay borrado ni carga en bloque. Ninguna lógica de proyección en el navegador.

### CLI (`cauce-cli`, D21)
- `cauce-cli revision semana [--semana AAAA-MM-DD] [--json]`: lee P1 con la `tz` de la config; `--semana` va tal cual como param (el servidor la lleva al lunes).
- `cauce-cli revision lista [--limit N] [--json]`: lee P2.
- `cauce-cli revision registrar --semana AAAA-MM-DD --nota "..." [--dry-run | --apply]`: valida que `--semana` sea una fecha, la lleva a su lunes y la muestra en el plan; valida la nota (≤ 2000 caracteres) antes de enviar; con `--apply` empuja `revision_semanal_registrada` con `device_id: "cli"` por `POST /sync/push`; por defecto, como las demás escrituras de la CLI, solo muestra el plan.

## 6. Dependencias y efectos sobre otros features

- Ningún feature consume `revision_semanal_registrada`.
- Este feature consume eventos de `alarmas` y de `calendario_google` (§3) sin modificarlos. Si alguno de ellos cambia (versión nueva, campo con otro significado), esta spec se revisa y se lanza junto con la del dueño. La lectura de disparos repite la de `alarmas` P4 y la de "calendario propio", la de `calendario_google` P1: si esas reglas cambian, se cambian aquí también.

## 7. Fixtures (tests de conformidad)

| Proyección | Caso | Qué verifica |
|------------|------|--------------|
| P1 | `caso_01_semana_vacia` | con eventos solo fuera de la semana y de la anterior: todos los conteos en 0, medianas `null`, `por_alarma` vacío, 7 filas de `por_dia` en 0, `nota` y `nota_anterior` `null`, `en_curso` verdadero |
| P1 | `caso_02_resultados_de_disparo` | `hecho`, `ignorada`, sin respuesta (sonando), pospuesta que no volvió a sonar (cuenta en `sin_respuesta` y en `pospuestas`); un `alarma_atendida` sin disparo no cuenta; mediana impar (2.2–2.4) |
| P1 | `caso_03_pospuesta_y_hecho` | pospuesta dos veces (con un reintento duplicado de `pospuesta_n`) y luego `hecho`: cuenta 1 disparo, 1 hecho, 1 pospuesta, segundos desde el último sonido; mediana par con `.5` |
| P1 | `caso_04_atencion_umbral` | 2 de 4 ignoradas → `atencion`; 3 de 3 → `atencion` y primera; 2 de 5 → no (menos de la mitad); 1 de 1 → no (menos de dos); orden por `atencion`, `ignoradas` y título (2.5) |
| P1 | `caso_05_limites_de_semana` | `America/La_Paz`: domingo 23:59 local queda en la semana anterior y lunes 00:00 en esta, para disparos y reuniones; un instante que en UTC ya es lunes pero en local es domingo; una reunión que empieza el domingo 23:30 y termina el lunes suma sus minutos al domingo (2.1, 2.6) |
| P1 | `caso_06_semana_param_mitad_de_semana` | `semana` jueves se lleva a su lunes; `now` en otra semana da `en_curso: false`; `anterior` y `nota_anterior` son relativos a la semana pedida (2.1) |
| P1 | `caso_07_reuniones_propias_ajenas_todo_el_dia` | cuentan las de `calendario == cuenta`, sin `calendario` y tentativas; no cuentan la del calendario de un colega, la de todo el día, la cancelada ni la rechazada (2.6) |
| P1 | `caso_08_reuniones_solapadas` | tres reuniones que se pisan entre sí dan 3 pares; una que empieza justo cuando otra termina no se pisa; una ajena que se pisa no cuenta (2.7) |
| P1 | `caso_09_reunion_movida_y_eliminada` | movida de martes a miércoles cuenta una vez en el nuevo día con la nueva duración; movida a la semana siguiente no cuenta; eliminada en Google no cuenta; eliminada y vuelta a sincronizar cuenta; una que ya pasó sin evento de eliminación cuenta (2.8) |
| P1 | `caso_10_semana_anterior` | disparos, ignoradas y reuniones de la semana anterior llenan `anterior`; lo de dos semanas atrás no (2.9) |
| P1 | `caso_11_nota_reregistrada` | registrada dos veces: gana el `ts` más nuevo; una de `ts` más viejo que llega después en el log no la pisa (2.10) |
| P1 | `caso_12_nota_anterior_y_vacia` | `nota_anterior` es la de la semana anterior (registrada con un miércoles, llevado a su lunes); la de dos semanas atrás no aparece; una nota vacía de esta semana es `texto: ""`, no `null` (2.10, 2.11) |
| P1 | `caso_13_alarma_sin_titulo` | alarma sin `alarma_creada` (`titulo` y `tipo` `null`); `gcal:` sin reunión conocida (`titulo null`, `tipo "reunion"`); título y tipo del estado vigente tras un `alarma_modificada`; los `null` van al final del orden |
| P1 | `caso_14_acuerdo_con_historial_disparos` | los mismos eventos que `alarmas/historial_disparos/caso_01_resultados`: los conteos, segundos y títulos coinciden con las filas de P4 (2.2) |
| P1 | `caso_15_semana_con_cambio_de_hora` | `Europe/Madrid`, semana del 19-10-2026 con fin del horario de verano: `hasta` es `desde + 169 h`; un disparo el domingo 23:30 CET está en la semana y uno el lunes 00:00 CET no (2.1) |
| P2 | `caso_01_orden_y_limite` | una fila por semana, la vigente (también contra un `ts` más viejo que llega después), semana desc, `limit 2` deja las dos más recientes; una semana registrada con otro día se lleva a su lunes |
| P2 | `caso_02_limite_por_defecto` | sin `limit`, 14 semanas registradas dan las 12 más recientes |

## 8. Fuera de alcance y decisiones

- La adherencia a remedios no entra en v1: ya la da `alarmas` P2 `adherencia_tratamiento`. `tipo` en `por_alarma` permite que un cliente agrupe los remedios.
- No hay borrado de una revisión: registrar otra vez la misma semana la reemplaza (2.10). "Eliminar" una intención es registrarla vacía.
- `revision_semanal_registrada` es estado completo de la semana (no un diff), así que la última por `ts` gana sin mezclar, venga de la web o de la CLI.
- Este feature no escribe nada en `alarmas` ni en `calendario_google`; solo lee sus eventos. La lectura de disparos y de "calendario propio" se repite aquí porque los features solo se hablan por eventos; el fixture `caso_14` prueba que coincide con `alarmas` P4.
- No hay recordatorio para hacer la revisión en v1 (sería una alarma creada a mano en `alarmas`).
- (agente) Pregunta abierta del orquestador, "¿se pueden contar las reuniones pasadas desde el log?": sí. El teléfono (`calendario_google`, §8 y `SyncDiff.kt`) solo emite `reunion_eliminada_en_origen` para ocurrencias con `inicio` futuro dentro de los 14 días que desaparecen; las que pasan no se eliminan. Regla tomada: cuenta el estado vigente por `reunion_id`, y pasar al pasado no cambia nada (2.8). Límite conocido: una reunión borrada en Google *después* de ocurrir sigue contando (no hay evento), y una reunión que nunca entró en la ventana de lectura del teléfono (p. ej. creada y realizada con el teléfono apagado) no existe en el log.
- (agente) `sin_respuesta` incluye las ocurrencias cuyo último resultado es `pospuesta` (la posposición no volvió a sonar): para una semana cerrada es una alarma que nadie terminó. Así hecho + ignoradas + sin respuesta = disparos. `pospuestas` es otra mirada: disparos pospuestos al menos una vez, cualquiera sea el final.
- (agente) Se cuentan todas las reuniones que empiezan en la semana, también las futuras de una semana en curso (lo planificado); `en_curso` le dice al cliente que la semana no terminó. Las canceladas y las rechazadas no cuentan, igual que no se ven ni suenan en `calendario_google` 2.4.
- (agente) Un disparo pertenece a la semana de su primer sonido (`disparada_at`), igual que el filtro `desde` de `alarmas` P4; una posposición que vuelve a sonar después del lunes 00:00 sigue en la semana anterior.
- (agente) `tz` es obligatoria en P1, como en `calendario_google` P1: sin zona no hay lunes local. P2 no usa `tz` ni filtra por `now`.
- (agente) Las proyecciones llevan `payload.semana` a su lunes aunque los productores deban mandar un lunes: un evento con otro día no se pierde ni crea una semana fantasma. La web y la CLI mandan siempre el lunes.
- (agente) `mediana_segundos` es un número (puede tener `.5`), no un entero, para no redondear con reglas distintas en Go, Kotlin y la web.
- (agente) `por_alarma` no trae `sin_respuesta` ni `pospuestas` por alarma en v1; el resumen semanal los trae en total.
- (agente) `minutos` de una reunión que cruza la medianoche se suman enteros a su día de inicio (la reunión "pertenece" al día en que empieza, decisión del dueño); no se reparten.
- (agente) En Android, un evento de tipo sin schema en el APK hace fallar la página entera del pull en builds debug (`SchemaEventValidator` → `InvalidEventException`, el cursor no avanza) y se guarda sin validar en release (`NoopEventValidator`). Por eso el requisito de §5 es solo reconstruir el APK con el schema nuevo; no hace falta código del teléfono para que el sync siga andando.

## 9. Changelog

- `v1` — 2026-12-01 — creación. Evento `revision_semanal_registrada` v1 (web, cli); P1 `resumen_semana` (disparos con la lectura de `alarmas` P4, reuniones propias con hora, semana anterior, nota de la semana y de la anterior) y P2 `revisiones`. Servidor con conformidad; Android solo proyecciones; web y CLI especificadas en §5. Fixtures iniciales escritos junto con el schema.
