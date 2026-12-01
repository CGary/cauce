#!/usr/bin/env bash
# End-to-end de revision_semanal contra un servidor aislado (binario real + SQLite real).
# Uso: scripts/e2e_revision_semanal.sh [--browser] [--keep]
#   --browser  además levanta la web (vite) y corre scripts/e2e/revision_semanal.hound.ts (necesita hound)
#   --keep     con --browser: deja servidor y web arriba al final (Ctrl-C para cortar)
# Nunca toca el servidor del dueño (8080), server/.env, deploy/data ni la config de cauce-cli:
# todo vive en un directorio temporal que se borra al salir.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"
browser=0
keep=0
for arg in "$@"; do
  case "$arg" in
    --browser) browser=1 ;;
    --keep) keep=1 ;;
    *) echo "unknown flag: $arg" >&2; exit 2 ;;
  esac
done

tmp=$(mktemp -d)
server_pid=''
vite_pid=''
fails=0
cleanup() {
  set +e
  [[ -z "$vite_pid" ]] || { kill -- "-$vite_pid" 2>/dev/null || kill "$vite_pid" 2>/dev/null; wait "$vite_pid" 2>/dev/null; }
  [[ -z "$server_pid" ]] || { kill "$server_pid" 2>/dev/null; wait "$server_pid" 2>/dev/null; }
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

pass() { printf 'PASS  %s\n' "$1"; }
fail() { printf 'FAIL  %s\n' "$1"; [[ -z "${2:-}" ]] || printf '      %s\n' "$2"; fails=$((fails + 1)); }
check() { # check <name> <command...>: PASS si el comando sale 0
  local name=$1; shift
  local out
  if out=$("$@" 2>&1); then pass "$name"; else fail "$name" "$(printf '%s' "$out" | head -c 600)"; fi
}
free_port() { python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
seed() { python3 scripts/e2e/revision_semanal_seed.py "$@"; }

# ---- binarios reales ----
mkdir -p "$tmp/bin" "$tmp/home" "$tmp/state" "$tmp/config"
(cd server && go build -o "$tmp/bin/cauce" ./cmd/cauce && go build -o "$tmp/bin/cauce-cli" ./cmd/cauce-cli)

port=$(free_port)
[[ "$port" != 8080 ]] || port=$(free_port)
api="http://127.0.0.1:$port"

start_server() { # start_server <db>
  CAUCE_ADDR="127.0.0.1:$port" CAUCE_DB_PATH="$1" CAUCE_USER_ID=e2e-user CAUCE_AUTH=off \
    "$tmp/bin/cauce" >>"$tmp/server.log" 2>&1 &
  server_pid=$!
  local deadline=$(( $(date +%s) + 20 ))
  until curl -fsS "$api/healthz" >/dev/null 2>&1; do
    if [[ $(date +%s) -ge $deadline ]] || ! kill -0 "$server_pid" 2>/dev/null; then
      echo "server did not start; log:" >&2; tail -n 30 "$tmp/server.log" >&2; exit 1
    fi
    sleep 0.2
  done
}
stop_server() {
  [[ -z "$server_pid" ]] && return 0
  kill "$server_pid" 2>/dev/null || true
  wait "$server_pid" 2>/dev/null || true
  server_pid=''
}
push() { # push <body-file> -> imprime el código HTTP; cuerpo en $tmp/push.out
  curl -sS -o "$tmp/push.out" -w '%{http_code}' -X POST "$api/sync/push" -H 'Content-Type: application/json' --data-binary @"$1"
}

# ---- CLI con config, token y estado desechables (nunca ~/.config/cauce-cli) ----
tz=America/La_Paz
printf '{"base_url": "%s", "user_id": "e2e-user", "tz": "%s"}\n' "$api" "$tz" > "$tmp/config/config.json"
# Token inventado: el servidor corre con CAUCE_AUTH=off, la CLI solo exige que el archivo exista con modo 600.
( umask 077; printf 'e2e-dummy-token-not-a-secret\n' > "$tmp/config/token" )
cat > "$tmp/bin/cli" <<EOF
#!/usr/bin/env bash
exec env HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/config" XDG_STATE_HOME="$tmp/state" \\
  "$tmp/bin/cauce-cli" "\$@" --config "$tmp/config/config.json" --token-file "$tmp/config/token" --json --no-input
EOF
chmod +x "$tmp/bin/cli"
cli="$tmp/bin/cli"
jq_py() { python3 -c "import json,sys; d=json.load(open(sys.argv[1])); $1" "$2"; }

# ---- 1. P1 de fixtures por HTTP contra el binario real ----
for fx in caso_04_atencion_umbral caso_10_semana_anterior; do
  file="schema/features/revision_semanal/fixtures/resumen_semana/$fx.json"
  stop_server
  start_server "$tmp/$fx.db"
  seed fixture "$file" > "$tmp/seed.json"
  code=$(push "$tmp/seed.json")
  if [[ "$code" != 200 ]]; then fail "seed $fx via /sync/push" "HTTP $code: $(head -c 300 "$tmp/push.out")"; continue; fi
  seed expected "$file" > "$tmp/expected.json"
  curl -fsS "$api/api/projections/revision_semanal/resumen_semana?$(seed params "$file")" > "$tmp/actual.json" || true
  check "resumen_semana over HTTP equals fixture $fx" \
    python3 -c 'import json,sys
e, a = (json.load(open(p)) for p in sys.argv[1:3])
if e != a:
    print("expected:", json.dumps(e, sort_keys=True)[:250]); print("actual:  ", json.dumps(a, sort_keys=True)[:250]); sys.exit(1)' \
    "$tmp/expected.json" "$tmp/actual.json"
done

# ---- 2. CLI: registrar, leer, reemplazar, listar ----
db="$tmp/cli.db"
stop_server
start_server "$db"
semana_dia=2026-11-25 # miércoles inventado; su lunes es 2026-11-23
lunes=2026-11-23
nota1='Nota e2e uno: menos pantallas a la noche.'
nota2='Nota e2e dos: caminar después de almorzar.'
count_events() { curl -fsS "$api/sync/pull?since=0" | python3 -c 'import json,sys; print(len(json.load(sys.stdin)["events"]))'; }

before=$(count_events)
"$cli" revision registrar --semana "$semana_dia" --nota "$nota1" --dry-run > "$tmp/dry.json" 2>&1 || true
after=$(count_events)
check "registrar --dry-run sends nothing (events $before -> $after) and saves a plan" \
  bash -c "[[ $before == $after ]] && ls '$tmp/state/cauce-cli/plans/'*.json >/dev/null 2>&1 && python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); assert d[\"ok\"], d' '$tmp/dry.json'"
check "registrar --dry-run plans the Monday ($semana_dia -> $lunes)" grep -q "\"$lunes\"" "$tmp/dry.json"

"$cli" revision registrar --semana "$semana_dia" --nota "$nota1" --apply > "$tmp/apply1.json" 2>&1 || true
check "registrar --apply is accepted" jq_py 'assert d["ok"] is True, d' "$tmp/apply1.json"

"$cli" revision semana --semana "$semana_dia" > "$tmp/semana1.json" 2>&1 || true
check "revision semana --json shows the note" \
  jq_py "assert d['data']['semana'] == '$lunes' and d['data']['nota']['texto'] == '''$nota1''', d['data'].get('nota')" "$tmp/semana1.json"

"$cli" revision registrar --semana "$lunes" --nota "$nota2" --apply > "$tmp/apply2.json" 2>&1 || true
check "registering the same week again is accepted and warns that it replaces" \
  jq_py "assert d['ok'] and any('replaces' in w and 'Nota e2e uno' in w for w in d['warnings']), d['warnings']" "$tmp/apply2.json"
"$cli" revision semana --semana "$lunes" > "$tmp/semana2.json" 2>&1 || true
check "revision semana shows the replacing note" \
  jq_py "assert d['data']['nota']['texto'] == '''$nota2''', d['data']['nota']" "$tmp/semana2.json"

"$cli" revision lista > "$tmp/lista.json" 2>&1 || true
check "revision lista --json lists the week once, with the new note" \
  jq_py "rows=[r for r in d['data']['items'] if r['semana']=='$lunes']; assert len(rows)==1 and rows[0]['nota']=='''$nota2''', d['data']" "$tmp/lista.json"

# ---- 3. Rechazos ----
long=$(python3 -c 'print("x" * 2001)')
before=$(count_events)
set +e; "$cli" revision registrar --semana "$lunes" --nota "$long" --apply > "$tmp/long.json" 2>&1; rc=$?; set -e
after=$(count_events)
check "CLI refuses a 2001-character note (exit $rc, nothing sent)" \
  bash -c "[[ $rc != 0 && $before == $after ]] && python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); assert d[\"ok\"] is False and d[\"error\"][\"code\"]==\"INVALID_ARGUMENT\" and d[\"error\"].get(\"field\")==\"nota\", d' '$tmp/long.json'"

python3 - "$tmp/bad.json" <<'PY'
import json, sys
ev = {"id": "e2e-bad-1", "user_id": "e2e-user", "device_id": "e2e", "type": "revision_semanal_registrada",
      "v": 1, "ts": "2026-11-28T12:00:00Z", "payload": {"semana": "2026-11-23", "nota": "x" * 2001}}
json.dump({"events": [ev]}, open(sys.argv[1], "w"))
PY
code=$(push "$tmp/bad.json")
check "server refuses an invalid revision_semanal_registrada with 400 (got $code)" test "$code" = 400
python3 - "$tmp/bad2.json" <<'PY'
import json, sys
ev = {"id": "e2e-bad-2", "user_id": "e2e-user", "device_id": "e2e", "type": "revision_semanal_registrada",
      "v": 1, "ts": "2026-11-28T12:00:00Z", "payload": {"semana": "23/11/2026", "nota": "fecha mal escrita"}}
json.dump({"events": [ev]}, open(sys.argv[1], "w"))
PY
code=$(push "$tmp/bad2.json")
check "server refuses a semana that is not YYYY-MM-DD with 400 (got $code)" test "$code" = 400

# ---- 4. Persistencia: reiniciar sobre el mismo SQLite ----
stop_server
start_server "$db"
"$cli" revision semana --semana "$lunes" > "$tmp/semana3.json" 2>&1 || true
check "after a server restart on the same SQLite the note is still there" \
  jq_py "assert d['data']['nota']['texto'] == '''$nota2''', d['data'].get('nota')" "$tmp/semana3.json"

# ---- 5. (opcional) navegador: web real + hound ----
if [[ "$browser" == 1 ]]; then
  if ! command -v hound >/dev/null 2>&1; then
    fail "browser e2e" "hound is not on PATH"
  else
    # Zona del sistema = zona del navegador headless; la semana sembrada se arma en esa zona.
    btz=${TZ:-$(timedatectl show -p Timezone --value 2>/dev/null || true)}
    [[ -n "$btz" ]] || btz=$(readlink /etc/localtime | sed 's|.*/zoneinfo/||')
    export TZ="$btz"
    printf '{"base_url": "%s", "user_id": "e2e-user", "tz": "%s"}\n' "$api" "$btz" > "$tmp/config/config.json"
    stop_server
    start_server "$tmp/browser.db"
    seed browser "$btz" > "$tmp/seed-browser.json"
    code=$(push "$tmp/seed-browser.json")
    [[ "$code" == 200 ]] || fail "seed browser week" "HTTP $code: $(head -c 300 "$tmp/push.out")"
    vport=$(free_port)
    # VITE_USER_ID = CAUCE_USER_ID del servidor aislado (si no, /sync/push da 400).
    # CAUCE_API_TOKEN inventado: pisa cualquier web/.env.local y no sirve contra el servidor real.
    # setsid: vite queda en su propio grupo de procesos y el trap lo corta entero (npm + node).
    (cd web && VITE_USER_ID=e2e-user CAUCE_DEV_API_ORIGIN="$api" CAUCE_API_TOKEN=e2e-dummy-token-not-a-secret \
      exec setsid npm run dev -- --port "$vport" --strictPort) >"$tmp/vite.log" 2>&1 &
    vite_pid=$!
    deadline=$(( $(date +%s) + 60 ))
    until curl -fsS "http://localhost:$vport/" >/dev/null 2>&1; do
      if [[ $(date +%s) -ge $deadline ]]; then fail "vite dev server" "$(tail -n 20 "$tmp/vite.log")"; break; fi
      sleep 0.5
    done
    url="http://localhost:$vport/revision_semanal/semana"
    set +e
    hound script run --file "$root/scripts/e2e/revision_semanal.hound.ts" --url "$url" \
      --arg "api=$api" --arg "cli=$cli" --json --no-input > "$tmp/hound.json"
    rc=$?
    set -e
    python3 - "$tmp/hound.json" <<'PY' || true
import json, sys
try:
    d = json.load(open(sys.argv[1]))
except Exception as e:
    print(f"FAIL  browser: could not read the hound result ({e})"); sys.exit(0)
data = d.get("data") or {}
for c in data.get("checks", []):
    print(("PASS  " if c.get("ok") else "FAIL  ") + "browser: " + c.get("name", "?") + ("" if c.get("ok") or not c.get("detail") else f"\n      {c['detail']}"))
if not d.get("ok"):
    err = d.get("error") or {}
    print(f"      hound: {err.get('code', '')} {err.get('message', '')} run dir: {data.get('runDir', '?')}")
PY
    if [[ "$rc" == 0 ]]; then pass "browser e2e (hound script run)"; else fail "browser e2e (hound script run)" "exit $rc"; fi
    if [[ "$keep" == 1 ]]; then
      echo "Server: $api   Web: $url   CLI: $cli   (Ctrl-C to stop and clean up)"
      wait "$vite_pid" || true
    fi
  fi
fi

if [[ "$fails" == 0 ]]; then
  echo 'revision_semanal e2e: PASS'
else
  echo "revision_semanal e2e: FAIL ($fails check(s))"
  exit 1
fi
