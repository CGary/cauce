#!/usr/bin/env python3
"""Datos inventados para los tests end-to-end de revision_semanal.

  fixture <fixture.json>   cuerpo de POST /sync/push con los eventos del fixture
  params <fixture.json>    query string con los params del fixture (now, tz, semana)
  expected <fixture.json>  el `expected` del fixture
  browser <tz>             cuerpo de POST /sync/push con una semana armada alrededor de hoy
                           (semana actual y anterior en la zona <tz>), para la prueba en navegador

Solo datos inventados: ningún dato real entra aquí.
"""
import json
import sys
import urllib.parse
from datetime import date, datetime, time, timedelta, timezone
from zoneinfo import ZoneInfo

USER = "e2e-user"


def envelope(prefix, i, ev):
    out = dict(ev)
    out["id"] = f"{prefix}-{i}-{ev.get('id', '')}"[:64]
    out["user_id"] = USER
    out["device_id"] = "e2e-seed"
    return out


def cmd_fixture(path):
    data = json.load(open(path))
    prefix = path.rsplit("/", 1)[-1].split("_")[1] if "_" in path else "fx"
    events = [envelope(f"fx{prefix}", i, ev) for i, ev in enumerate(data["events"])]
    print(json.dumps({"events": events}))


def cmd_params(path):
    params = json.load(open(path))["params"]
    print(urllib.parse.urlencode({k: str(v) for k, v in params.items()}))


def cmd_expected(path):
    print(json.dumps(json.load(open(path))["expected"]))


def cmd_browser(tz_name):
    tz = ZoneInfo(tz_name)
    today = datetime.now(tz).date()
    monday = today - timedelta(days=today.weekday())
    prev = monday - timedelta(days=7)
    events = []

    def utc(day, hh, mm=0, ss=0):
        local = datetime.combine(day, time(hh, mm, ss), tzinfo=tz)
        return local.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")

    def add(type_, v, ts, payload):
        events.append({
            "id": f"br-{len(events):03d}-{type_}"[:64],
            "user_id": USER,
            "device_id": "e2e-seed",
            "type": type_,
            "v": v,
            "ts": ts,
            "payload": payload,
        })

    created = utc(prev - timedelta(days=14), 9)
    for alarma_id, titulo, hora in (("a1", "Vitaminas de prueba", "08:00"),
                                    ("a2", "Caminar 20 min", "18:00"),
                                    ("a3", "Leer un capítulo", "21:00")):
        add("alarma_creada", 3, created, {
            "alarma_id": alarma_id, "titulo": titulo, "tipo": "otro",
            "hora": hora, "repeticion": {"freq": "DAILY"},
        })

    def ring(alarma_id, day, hh, accion=None, after=0):
        fired = utc(day, hh)
        add("alarma_disparada", 1, fired, {"alarma_id": alarma_id, "programada_para": fired})
        if accion:
            t = (datetime.strptime(fired, "%Y-%m-%dT%H:%M:%SZ") + timedelta(seconds=after)).strftime("%Y-%m-%dT%H:%M:%SZ")
            add("alarma_atendida", 1, t, {"alarma_id": alarma_id, "programada_para": fired, "accion": accion})

    # Semana actual: a1 ignorada 2 de 3 (pide atención), a2 hecha 2 de 2, a3 sin respuesta.
    ring("a1", monday, 8, "ignorada", 120)
    ring("a1", monday + timedelta(days=1), 8, "ignorada", 60)
    ring("a1", monday + timedelta(days=2), 8, "hecho", 30)
    ring("a2", monday, 18, "hecho", 90)
    ring("a2", monday + timedelta(days=1), 18, "hecho", 45)
    ring("a3", monday + timedelta(days=1), 21)
    # Semana anterior: menos actividad, para que la navegación cambie los números.
    ring("a1", prev, 8, "hecho", 20)
    ring("a2", prev + timedelta(days=1), 18, "ignorada", 60)

    def meeting(rid, day, hh, mm, minutes):
        start = utc(day, hh, mm)
        end = (datetime.strptime(start, "%Y-%m-%dT%H:%M:%SZ") + timedelta(minutes=minutes)).strftime("%Y-%m-%dT%H:%M:%SZ")
        add("reunion_sincronizada", 1, utc(prev - timedelta(days=1), 7), {
            "reunion_id": rid, "serie_id": rid.split(":")[0], "cuenta": "yo@example.com",
            "titulo": f"Reunión de prueba {rid}", "inicio": start, "fin": end,
            "todo_el_dia": False, "recordatorio_min": 10,
            "estado": "confirmada", "respuesta": "aceptada",
        })

    # Semana actual: dos reuniones que se pisan el martes y una el jueves.
    meeting("r1:1", monday + timedelta(days=1), 10, 0, 60)
    meeting("r2:1", monday + timedelta(days=1), 10, 30, 60)
    meeting("r3:1", monday + timedelta(days=3), 15, 0, 45)
    meeting("r4:1", prev + timedelta(days=2), 9, 0, 30)

    add("revision_semanal_registrada", 1, utc(prev + timedelta(days=6), 20), {
        "semana": prev.isoformat(),
        "nota": "Nota de prueba de la semana anterior: caminar todos los días.",
    })
    print(json.dumps({"events": events}))


def main():
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    cmd, arg = sys.argv[1], sys.argv[2]
    {"fixture": cmd_fixture, "params": cmd_params, "expected": cmd_expected, "browser": cmd_browser}[cmd](arg)


if __name__ == "__main__":
    main()
