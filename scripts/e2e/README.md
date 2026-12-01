# Tests end-to-end

Pruebas que levantan las piezas reales (binario del servidor, SQLite, `cauce-cli`, la web en Vite y un navegador) contra un stack **aislado** con datos inventados. Nunca usan el servidor del dueño (puerto 8080), `server/.env`, `deploy/data/` ni la config de `cauce-cli`: todo vive en un directorio temporal que se borra al salir.

## revision_semanal

```sh
just e2e-revision                                  # API + CLI (no necesita navegador)
just e2e-revision --browser                        # además, la página en un navegador con sitehound (hound en el PATH)
bash scripts/e2e_revision_semanal.sh --browser --keep   # deja el stack arriba para mirarlo; Ctrl-C limpia
```

`scripts/e2e_revision_semanal.sh` compila `cauce` y `cauce-cli`, arranca el servidor en un puerto libre con `CAUCE_AUTH=off` y una base temporal, y comprueba:

- P1 `resumen_semana` por HTTP contra el binario real devuelve el `expected` de dos fixtures (`caso_04`, `caso_10`);
- `cauce-cli revision registrar` con `--dry-run` no envía nada, con `--apply` se acepta, registrar otra vez reemplaza y avisa, `revision semana` y `revision lista` muestran la nota;
- la CLI rechaza una nota de más de 2000 caracteres y el servidor responde 400 a un evento inválido;
- la nota sigue ahí después de reiniciar el servidor sobre el mismo SQLite.

Imprime una línea `PASS`/`FAIL` por comprobación y sale distinto de 0 si alguna falla.

Con `--browser` siembra además una semana alrededor de hoy (en la zona del sistema, que es la del navegador headless) con `revision_semanal_seed.py browser <tz>`, levanta la web con `npm run dev` apuntando al servidor aislado y corre `revision_semanal.hound.ts`.

### Correr solo la prueba del navegador

Con el stack aislado levantado a mano (puertos de ejemplo; nunca 8080):

```sh
tmp=$(mktemp -d)
(cd server && go build -o "$tmp/cauce" ./cmd/cauce && go build -o "$tmp/cauce-cli" ./cmd/cauce-cli)
CAUCE_ADDR=127.0.0.1:18471 CAUCE_DB_PATH="$tmp/cauce.db" CAUCE_USER_ID=e2e-user CAUCE_AUTH=off "$tmp/cauce" &
python3 scripts/e2e/revision_semanal_seed.py browser "$(timedatectl show -p Timezone --value)" \
  | curl -sS -X POST http://127.0.0.1:18471/sync/push -H 'Content-Type: application/json' --data-binary @-
(cd web && VITE_USER_ID=e2e-user CAUCE_DEV_API_ORIGIN=http://127.0.0.1:18471 npm run dev -- --port 18472) &
```

`VITE_USER_ID` tiene que ser igual a `CAUCE_USER_ID`, o el push de la web responde 400. Para la CLI hace falta un ejecutable que la corra contra ese servidor con config, token y estado desechables y `--json --no-input` (el script principal lo arma en `$tmp/bin/cli`): un `config.json` con `{"base_url": "http://127.0.0.1:18471", "user_id": "e2e-user", "tz": "<zona>"}`, un token inventado en un archivo con modo 600, y `XDG_STATE_HOME` en el temporal para que los planes de `--dry-run` no caigan en tu `~/.local/state`.

```sh
hound script run --file scripts/e2e/revision_semanal.hound.ts \
  --url http://localhost:18472/revision_semanal/semana \
  --arg api=http://127.0.0.1:18471 --arg cli=<wrapper> --json --no-input
```

Vite escucha en `localhost` (IPv6): usá `http://localhost:<puerto>`, no `127.0.0.1`. Agregá `--arg strict_layout=1` para que una palabra partida en dos líneas a 375 px falle en vez de solo avisar.

El script compara la página con P1 leído directo de la API (contadores, mediana, reuniones, solapes, barras por día, filas por alarma y la marca de «pide atención»), navega semanas, guarda una nota desde la web y la lee con la CLI, escribe otra con la CLI y la busca en la página, simula la API caída cortando las llamadas en el navegador y comprueba el ancho de teléfono. Las capturas (`desktop-1280.png`, `phone-375.png`) quedan en la carpeta privada de sitehound (`data.runDir`), nunca en el repo.
