package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestLunesDe(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"2026-11-23", "2026-11-23", true}, // Monday
		{"2026-11-26", "2026-11-23", true}, // Thursday
		{"2026-11-29", "2026-11-23", true}, // Sunday
		{"2026-12-01", "2026-11-30", true}, // month change
		{"2027-01-01", "2026-12-28", true}, // year change
		{"2026-13-01", "", false},
		{"23/11/2026", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		got, ok := lunesDe(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("lunesDe(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestFmtDelta(t *testing.T) {
	tests := []struct {
		cur, prev int
		want      string
	}{
		{12, 10, "(antes 10, +2)"},
		{3, 7, "(antes 7, -4)"},
		{5, 5, "(antes 5, igual)"},
		{0, 0, "(antes 0, igual)"},
	}
	for _, tt := range tests {
		if got := fmtDelta(tt.cur, tt.prev); got != tt.want {
			t.Errorf("fmtDelta(%d, %d) = %q, want %q", tt.cur, tt.prev, got, tt.want)
		}
	}
}

func TestFmtDeltaMin(t *testing.T) {
	if got := fmtDeltaMin(120, 30); got != "(antes 30 min, +1 h 30 min)" {
		t.Errorf("got %q", got)
	}
	if got := fmtDeltaMin(30, 60); got != "(antes 1 h, -30 min)" {
		t.Errorf("got %q", got)
	}
	if got := fmtDeltaMin(0, 0); got != "(antes 0 min, igual)" {
		t.Errorf("got %q", got)
	}
}

func TestFmtMinutos(t *testing.T) {
	tests := map[int]string{0: "0 min", 45: "45 min", 60: "1 h", 120: "2 h", 210: "3 h 30 min"}
	for in, want := range tests {
		if got := fmtMinutos(in); got != want {
			t.Errorf("fmtMinutos(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFmtSegundos(t *testing.T) {
	half, whole := 14.5, 20.0
	if got := fmtSegundos(&half); got != "14.5 s" {
		t.Errorf("got %q", got)
	}
	if got := fmtSegundos(&whole); got != "20 s" {
		t.Errorf("got %q", got)
	}
	if got := fmtSegundos(nil); got != "-" {
		t.Errorf("got %q", got)
	}
}

func TestValidateNota(t *testing.T) {
	tests := []struct {
		name string
		nota string
		bad  bool
	}{
		{"empty", "", false},
		{"short", "dormir temprano", false},
		{"2000 ascii", strings.Repeat("a", 2000), false},
		{"2000 multibyte", strings.Repeat("ñ", 2000), false},
		{"2001", strings.Repeat("a", 2001), true},
		{"2001 multibyte", strings.Repeat("ñ", 2001), true},
	}
	for _, tt := range tests {
		err := validateNota(tt.nota)
		if (err != nil) != tt.bad || (err != nil && err.Code != CodeInvalidArgument) {
			t.Errorf("%s: err = %v", tt.name, err)
		}
	}
}

func TestTruncRunes(t *testing.T) {
	if got := truncRunes("corto", 10); got != "corto" {
		t.Errorf("got %q", got)
	}
	if got := truncRunes("ñandú largo", 5); got != "ñand…" {
		t.Errorf("got %q", got)
	}
}

func TestNotaHuman(t *testing.T) {
	if got := notaHuman(""); !strings.Contains(got, "sin intención") {
		t.Errorf("empty = %q", got)
	}
	if got := notaHuman("uno\ndos\n"); got != "  uno\n  dos\n" {
		t.Errorf("multiline = %q", got)
	}
}

// revSeed is invented data: week 2026-11-23 (clock: Tuesday 24/11, La Paz)
// with two meetings that overlap, one alarm that asks for attention and one
// that was done; the previous week has one ignored firing, one meeting and a
// note.
func revSeed(h *harness) {
	h.seed(
		`{"id":"r1","user_id":"u1","device_id":"test","type":"alarma_creada","v":3,"ts":"2026-11-10T10:00:00Z",
		 "payload":{"alarma_id":"a1","titulo":"despertar","tipo":"otro","hora":"08:15","repeticion":{"freq":"DAILY"}}}`,
		`{"id":"r2","user_id":"u1","device_id":"test","type":"alarma_creada","v":3,"ts":"2026-11-10T10:00:00Z",
		 "payload":{"alarma_id":"a2","titulo":"regar","tipo":"otro","hora":"09:00","repeticion":{"freq":"DAILY"}}}`,
		`{"id":"r3","user_id":"u1","device_id":"test","type":"alarma_disparada","v":1,"ts":"2026-11-23T12:15:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-23T12:15:00Z"}}`,
		`{"id":"r4","user_id":"u1","device_id":"test","type":"alarma_atendida","v":1,"ts":"2026-11-23T12:17:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-23T12:15:00Z","accion":"ignorada"}}`,
		`{"id":"r5","user_id":"u1","device_id":"test","type":"alarma_disparada","v":1,"ts":"2026-11-24T12:15:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-24T12:15:00Z"}}`,
		`{"id":"r6","user_id":"u1","device_id":"test","type":"alarma_atendida","v":1,"ts":"2026-11-24T12:16:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-24T12:15:00Z","accion":"ignorada"}}`,
		`{"id":"r7","user_id":"u1","device_id":"test","type":"alarma_disparada","v":1,"ts":"2026-11-23T13:00:00Z","payload":{"alarma_id":"a2","programada_para":"2026-11-23T13:00:00Z"}}`,
		`{"id":"r8","user_id":"u1","device_id":"test","type":"alarma_atendida","v":1,"ts":"2026-11-23T13:00:10Z","payload":{"alarma_id":"a2","programada_para":"2026-11-23T13:00:00Z","accion":"hecho"}}`,
		`{"id":"r9","user_id":"u1","device_id":"test","type":"alarma_disparada","v":1,"ts":"2026-11-17T12:15:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-17T12:15:00Z"}}`,
		`{"id":"r10","user_id":"u1","device_id":"test","type":"alarma_atendida","v":1,"ts":"2026-11-17T12:16:00Z","payload":{"alarma_id":"a1","programada_para":"2026-11-17T12:15:00Z","accion":"ignorada"}}`,
		`{"id":"r11","user_id":"u1","device_id":"test","type":"reunion_sincronizada","v":1,"ts":"2026-11-24T10:00:00Z",
		 "payload":{"reunion_id":"m1:1","serie_id":"m1","cuenta":"yo@example.com","titulo":"Planificación","inicio":"2026-11-25T14:00:00Z","fin":"2026-11-25T15:00:00Z",
		 "todo_el_dia":false,"recordatorio_min":10,"estado":"confirmada","respuesta":"aceptada"}}`,
		`{"id":"r12","user_id":"u1","device_id":"test","type":"reunion_sincronizada","v":1,"ts":"2026-11-24T10:00:00Z",
		 "payload":{"reunion_id":"m2:1","serie_id":"m2","cuenta":"yo@example.com","titulo":"Demo","inicio":"2026-11-25T14:30:00Z","fin":"2026-11-25T15:30:00Z",
		 "todo_el_dia":false,"recordatorio_min":10,"estado":"confirmada","respuesta":"aceptada"}}`,
		`{"id":"r13","user_id":"u1","device_id":"test","type":"reunion_sincronizada","v":1,"ts":"2026-11-18T10:00:00Z",
		 "payload":{"reunion_id":"m3:1","serie_id":"m3","cuenta":"yo@example.com","titulo":"Sync","inicio":"2026-11-18T14:00:00Z","fin":"2026-11-18T14:30:00Z",
		 "todo_el_dia":false,"recordatorio_min":10,"estado":"confirmada","respuesta":"aceptada"}}`,
		`{"id":"r14","user_id":"u1","device_id":"web","type":"revision_semanal_registrada","v":1,"ts":"2026-11-22T20:00:00Z","payload":{"semana":"2026-11-16","nota":"Dormir antes de las 23"}}`,
	)
}

func TestRevisionSemana(t *testing.T) {
	h := newHarness(t)
	revSeed(h)
	res := h.mustOK("revision", "semana")
	d := res.data()
	if d["semana"] != "2026-11-23" || d["en_curso"] != true || d["nota"] != nil {
		t.Fatalf("semana = %s", res.stdout)
	}
	al := d["alarmas"].(map[string]any)
	if al["disparos"] != float64(3) || al["hecho"] != float64(1) || al["ignoradas"] != float64(2) || al["mediana_segundos"] != float64(10) {
		t.Fatalf("alarmas = %v", al)
	}
	por := al["por_alarma"].([]any)
	if first := por[0].(map[string]any); first["alarma_id"] != "a1" || first["atencion"] != true {
		t.Fatalf("por_alarma = %v", por)
	}
	reu := d["reuniones"].(map[string]any)
	if reu["cantidad"] != float64(2) || reu["minutos"] != float64(120) || reu["solapes"] != float64(1) {
		t.Fatalf("reuniones = %v", reu)
	}
	if d["anterior"].(map[string]any)["ignoradas"] != float64(1) || d["nota_anterior"].(map[string]any)["texto"] != "Dormir antes de las 23" {
		t.Fatalf("anterior = %s", res.stdout)
	}
	if res.out["input"].(map[string]any)["tz"] != "America/La_Paz" || !hasNext(res, "cauce-cli revision registrar --semana 2026-11-23") {
		t.Fatalf("input/next = %s", res.stdout)
	}

	// A Thursday of last week: its Monday, closed, with its own note.
	past := h.mustOK("revision", "semana", "--semana", "2026-11-19").data()
	if past["semana"] != "2026-11-16" || past["en_curso"] != false || past["nota"].(map[string]any)["texto"] != "Dormir antes de las 23" {
		t.Fatalf("past = %v", past)
	}

	h.expectErr(CodeInvalidArgument, 2, "revision", "semana", "--semana", "2026-13-01")
	h.expectErr(CodeInvalidArgument, 2, "revision", "semana", "--semana", "ayer")
	h.expectErr(CodeInvalidArgument, 2, "revision", "semana", "--tz", "Mars/Olympus")
}

func TestRevisionSemanaHuman(t *testing.T) {
	h := newHarness(t)
	revSeed(h)
	code, out := h.runHuman("revision", "semana")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"Semana del 23/11 al 29/11 (en curso)",
		"3 disparos (antes 1, +2)",
		"1 hecha, 2 ignoradas (antes 1, +1)",
		"mediana 10 s",
		"! despertar: 2 de 2 ignoradas, 0 hechas",
		"2 reuniones (antes 1, +1), 2 h (antes 30 min, +1 h 30 min)",
		"1 solape",
		"mié 25/11: 2 reuniones, 2 h",
		"Intención de la semana anterior (16/11):\n  Dormir antes de las 23",
		"Intención de esta semana: sin registrar.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("human output lacks %q", want)
		}
	}
	if strings.Index(out, "! despertar") > strings.Index(out, "regar") {
		t.Errorf("alarm flagged atencion is not first:\n%s", out)
	}
	t.Logf("revision semana (human):\n%s", out)
}

func TestRevisionLista(t *testing.T) {
	h := newHarness(t)
	empty := h.mustOK("revision", "lista")
	if len(items(empty)) != 0 || empty.data()["count"] != float64(0) {
		t.Fatalf("empty = %s", empty.stdout)
	}
	h.seed(
		`{"id":"l1","user_id":"u1","device_id":"web","type":"revision_semanal_registrada","v":1,"ts":"2026-11-15T20:00:00Z","payload":{"semana":"2026-11-09","nota":"Ordenar el escritorio"}}`,
		`{"id":"l2","user_id":"u1","device_id":"web","type":"revision_semanal_registrada","v":1,"ts":"2026-11-22T20:00:00Z","payload":{"semana":"2026-11-16","nota":""}}`,
	)
	got := items(h.mustOK("revision", "lista"))
	if len(got) != 2 || got[0]["semana"] != "2026-11-16" || got[0]["nota"] != "" || got[1]["nota"] != "Ordenar el escritorio" {
		t.Fatalf("lista = %v", got)
	}
	if n := len(items(h.mustOK("revision", "lista", "--limit", "1"))); n != 1 {
		t.Fatalf("limit 1 gave %d", n)
	}
	h.expectErr(CodeInvalidArgument, 2, "revision", "lista", "--limit", "0")

	code, out := h.runHuman("revision", "lista")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 4 || !strings.Contains(lines[2], "2026-11-16") || !strings.Contains(lines[2], "(sin intención)") ||
		!strings.Contains(lines[3], "Ordenar el escritorio") {
		t.Fatalf("human lista =\n%s", out)
	}
	t.Logf("revision lista (human):\n%s", out)
}

func TestRevisionRegistrar(t *testing.T) {
	h := newHarness(t)
	// Dry run with a Wednesday: nothing sent, the plan carries the Monday.
	planned := h.mustOK("revision", "registrar", "--semana", "2026-11-25", "--nota", "Caminar 20 minutos", "--dry-run")
	if planned.data()["dry_run"] != true || h.eventCount() != 0 || planned.out["input"].(map[string]any)["semana_lunes"] != "2026-11-23" {
		t.Fatalf("dry run = %s", planned.stdout)
	}
	if strings.HasPrefix(planned.data()["plan_id"].(string), "rev_") == false {
		t.Fatalf("plan id = %v", planned.data()["plan_id"])
	}
	ch := planned.data()["changes"].([]any)[0].(map[string]any)
	if ch["kind"] != "create" || ch["semana"] != "2026-11-23" || strings.Contains(fmtWarnings(planned), "replaces") {
		t.Fatalf("changes = %v", ch)
	}

	// Applying the saved plan sends it with device_id cli.
	applied := h.mustOK("plan", "apply", "--plan-id", planned.data()["plan_id"].(string), "--apply")
	if applied.data()["accepted"] != float64(1) || applied.data()["server_seq"] == nil || applied.data()["phone_received"] != false {
		t.Fatalf("apply plan = %s", applied.stdout)
	}
	evs, _ := h.st.Events(context.Background(), "u1")
	var payload map[string]any
	_ = json.Unmarshal(evs[0].Payload, &payload)
	if len(evs) != 1 || evs[0].DeviceID != "cli" || evs[0].Type != "revision_semanal_registrada" || payload["semana"] != "2026-11-23" || payload["nota"] != "Caminar 20 minutos" {
		t.Fatalf("event = %+v payload %v", evs[0], payload)
	}

	// Direct apply for a week that already has a note: warns and replaces.
	again := h.mustOK("revision", "registrar", "--semana", "2026-11-23", "--nota", "Caminar 30 minutos", "--apply")
	if !strings.Contains(fmtWarnings(again), "already has a note") || !strings.Contains(fmtWarnings(again), "Caminar 20 minutos") {
		t.Fatalf("no replace warning: %s", again.stdout)
	}
	if again.data()["changes"].([]any)[0].(map[string]any)["kind"] != "modify" || again.data()["server_seq"] == nil || !hasNext(again, "cauce-cli revision semana --semana 2026-11-23") {
		t.Fatalf("apply = %s", again.stdout)
	}
	week := h.mustOK("revision", "semana", "--semana", "2026-11-23").data()
	if week["nota"].(map[string]any)["texto"] != "Caminar 30 minutos" {
		t.Fatalf("week = %v", week)
	}

	// An empty note is valid: reviewed without an intention.
	empty := h.mustOK("revision", "registrar", "--semana", "2026-11-30", "--nota", "", "--apply")
	if empty.data()["accepted"] != float64(1) {
		t.Fatalf("empty = %s", empty.stdout)
	}
	blank := h.mustOK("revision", "semana", "--semana", "2026-11-30").data()
	if blank["nota"] == nil || blank["nota"].(map[string]any)["texto"] != "" {
		t.Fatalf("blank = %v", blank)
	}
}

func TestRevisionRegistrarInvalid(t *testing.T) {
	h := newHarness(t)
	before := h.eventCount()
	h.expectErr(CodeInvalidArgument, 2, "revision", "registrar", "--semana", "2026-11-23", "--nota", strings.Repeat("a", 2001), "--dry-run")
	h.expectErr(CodeInvalidArgument, 2, "revision", "registrar", "--semana", "2026-02-30", "--nota", "x", "--apply")
	h.expectErr(CodeInvalidArgument, 2, "revision", "registrar", "--semana", "ayer", "--nota", "x", "--apply")
	h.expectErr(CodeMissingRequiredFlag, 2, "revision", "registrar", "--nota", "x", "--apply")
	h.expectErr(CodeMissingRequiredFlag, 2, "revision", "registrar", "--semana", "2026-11-23", "--apply")
	h.expectErr(CodeMissingRequiredFlag, 2, "revision", "registrar", "--semana", "2026-11-23", "--nota", "x")
	if h.eventCount() != before {
		t.Fatalf("an invalid call wrote events")
	}
	// 2000 characters is the limit and is accepted.
	h.mustOK("revision", "registrar", "--semana", "2026-11-23", "--nota", strings.Repeat("ñ", 2000), "--dry-run")
}

func fmtWarnings(r result) string {
	w, _ := r.out["warnings"].([]any)
	var parts []string
	for _, x := range w {
		parts = append(parts, x.(string))
	}
	return strings.Join(parts, "\n")
}
