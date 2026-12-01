package revision_semanal

import (
	"fmt"
	"reflect"
	"testing"

	"cauce/server/internal/core/event"
)

func ev(id, typ string, v int, ts, payload string) event.Envelope {
	return event.Envelope{ID: id, UserID: "u1", DeviceID: "test", Type: typ, V: v, TS: ts, Payload: []byte(payload)}
}

func disparada(id, alarma, prog, ts string) event.Envelope {
	return ev(id, "alarma_disparada", 1, ts, fmt.Sprintf(`{"alarma_id":%q,"programada_para":%q}`, alarma, prog))
}

func atendida(id, alarma, prog, ts, accion string, n int) event.Envelope {
	extra := ""
	if n > 0 {
		extra = fmt.Sprintf(`,"pospuesta_n":%d`, n)
	}
	return ev(id, "alarma_atendida", 1, ts,
		fmt.Sprintf(`{"alarma_id":%q,"programada_para":%q,"accion":%q%s}`, alarma, prog, accion, extra))
}

func TestEmparejarDisparos(t *testing.T) {
	const p = "2026-11-25T12:00:00Z"
	type res struct {
		resultado string
		segundos  int
		pospuesta int
		at        string
	}
	tests := []struct {
		name   string
		events []event.Envelope
		want   []res
	}{
		{"hecho", []event.Envelope{
			disparada("1", "a1", p, "2026-11-25T12:00:02Z"),
			atendida("2", "a1", p, "2026-11-25T12:00:12Z", "hecho", 0),
		}, []res{{"hecho", 10, 0, "2026-11-25T12:00:02Z"}}},
		{"no answer yet", []event.Envelope{
			disparada("1", "a1", p, "2026-11-25T12:00:00Z"),
		}, []res{{"", 0, 0, "2026-11-25T12:00:00Z"}}},
		{"snoozed and rang again: no answer", []event.Envelope{
			disparada("1", "a1", p, "2026-11-25T12:00:00Z"),
			atendida("2", "a1", p, "2026-11-25T12:00:30Z", "pospuesta", 1),
			disparada("3", "a1", p, "2026-11-25T12:10:30Z"),
		}, []res{{"", 0, 1, "2026-11-25T12:00:00Z"}}},
		{"snoozed twice with a retry, then hecho from the last ring", []event.Envelope{
			disparada("1", "a1", p, "2026-11-25T12:00:00Z"),
			atendida("2", "a1", p, "2026-11-25T12:00:30Z", "pospuesta", 1),
			atendida("3", "a1", p, "2026-11-25T12:00:31Z", "pospuesta", 1),
			disparada("4", "a1", p, "2026-11-25T12:10:30Z"),
			atendida("5", "a1", p, "2026-11-25T12:11:00Z", "pospuesta", 2),
			disparada("6", "a1", p, "2026-11-25T12:21:00Z"),
			atendida("7", "a1", p, "2026-11-25T12:21:07Z", "hecho", 0),
		}, []res{{"hecho", 7, 2, "2026-11-25T12:00:00Z"}}},
		{"answer without a ring makes no occurrence", []event.Envelope{
			atendida("1", "a1", p, "2026-11-25T12:00:09Z", "hecho", 0),
		}, nil},
		{"out-of-order input: the latest ts wins, ties go to the later event", []event.Envelope{
			atendida("1", "a1", p, "2026-11-25T12:02:00Z", "ignorada", 0),
			disparada("2", "a1", p, "2026-11-25T12:00:00Z"),
			atendida("3", "a1", p, "2026-11-25T12:01:00Z", "hecho", 0),
		}, []res{{"ignorada", 120, 0, "2026-11-25T12:00:00Z"}}},
		{"equal ts: later in input wins", []event.Envelope{
			disparada("1", "a1", p, "2026-11-25T12:00:00Z"),
			atendida("2", "a1", p, "2026-11-25T12:01:00Z", "hecho", 0),
			atendida("3", "a1", p, "2026-11-25T12:01:00Z", "ignorada", 0),
		}, []res{{"ignorada", 60, 0, "2026-11-25T12:00:00Z"}}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := emparejarDisparos(tc.events)
			if err != nil {
				t.Fatal(err)
			}
			var gotRes []res
			for _, d := range got {
				gotRes = append(gotRes, res{d.resultado, d.segundos, d.vecesPospuesta, formatTS(d.disparadaAt)})
			}
			if !reflect.DeepEqual(gotRes, tc.want) {
				t.Fatalf("got %+v, want %+v", gotRes, tc.want)
			}
		})
	}
}

func TestEmparejarDisparosIgnoresOtherVersionsAndBadPayload(t *testing.T) {
	got, err := emparejarDisparos([]event.Envelope{
		ev("1", "alarma_disparada", 2, "2026-11-25T12:00:00Z", `{"alarma_id":"a1","programada_para":"x"}`),
	})
	if err != nil || len(got) != 0 {
		t.Fatalf("v2 should be ignored: %v %v", got, err)
	}
	if _, err := emparejarDisparos([]event.Envelope{ev("1", "alarma_disparada", 1, "2026-11-25T12:00:00Z", `[]`)}); err == nil {
		t.Fatal("want error for a non-object payload")
	}
}

func TestEtiquetas(t *testing.T) {
	events := []event.Envelope{
		ev("1", "alarma_creada", 3, "2026-11-01T10:00:00Z", `{"alarma_id":"a1","titulo":"Pastilla","tipo":"otro"}`),
		ev("2", "alarma_modificada", 2, "2026-11-10T10:00:00Z", `{"alarma_id":"a1","titulo":"Pastilla de hierro","tipo":"remedio"}`),
		// An older modification arriving later does not win.
		ev("3", "alarma_modificada", 3, "2026-11-05T10:00:00Z", `{"alarma_id":"a1","titulo":"Vieja","tipo":"otro"}`),
		// v1 is never read.
		ev("4", "alarma_creada", 1, "2026-11-01T10:00:00Z", `{"alarma_id":"a2","titulo":"v1","tipo":"otro"}`),
		ev("5", "reunion_sincronizada", 1, "2026-11-20T10:00:00Z", `{"reunion_id":"r7:1","titulo":"Planificación"}`),
	}
	de, err := etiquetas(events)
	if err != nil {
		t.Fatal(err)
	}
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	tests := []struct{ id, titulo, tipo string }{
		{"a1", "Pastilla de hierro", "remedio"},
		{"a2", "<nil>", "<nil>"},
		{"a9", "<nil>", "<nil>"},
		{"gcal:r7:1", "Planificación", "reunion"},
		{"gcal:r404:1", "<nil>", "reunion"},
	}
	for _, tc := range tests {
		e := de(tc.id)
		if str(e.titulo) != tc.titulo || str(e.tipo) != tc.tipo {
			t.Errorf("%s: got (%s, %s), want (%s, %s)", tc.id, str(e.titulo), str(e.tipo), tc.titulo, tc.tipo)
		}
	}
}

func TestPideAtencion(t *testing.T) {
	tests := []struct {
		ignoradas, disparos int
		want                bool
	}{
		{2, 4, true},  // exactly half
		{3, 3, true},  // all
		{2, 5, false}, // below half
		{1, 1, false}, // fewer than two
		{0, 0, false},
		{2, 2, true},
	}
	for _, tc := range tests {
		if got := pideAtencion(tc.ignoradas, tc.disparos); got != tc.want {
			t.Errorf("pideAtencion(%d, %d) = %v, want %v", tc.ignoradas, tc.disparos, got, tc.want)
		}
	}
}

func TestMediana(t *testing.T) {
	tests := []struct {
		in   []int
		want any // nil or float64
	}{
		{nil, nil},
		{[]int{7}, 7.0},
		{[]int{30, 5, 10}, 10.0},
		{[]int{20, 7}, 13.5},
		{[]int{4, 15}, 9.5},
		{[]int{1, 2, 3, 100}, 2.5},
	}
	for _, tc := range tests {
		got := mediana(tc.in)
		switch want := tc.want.(type) {
		case nil:
			if got != nil {
				t.Errorf("mediana(%v) = %v, want nil", tc.in, *got)
			}
		case float64:
			if got == nil || *got != want {
				t.Errorf("mediana(%v) = %v, want %v", tc.in, got, want)
			}
		}
	}
	in := []int{3, 1, 2}
	mediana(in)
	if !reflect.DeepEqual(in, []int{3, 1, 2}) {
		t.Errorf("mediana mutated its input: %v", in)
	}
}

func TestOrdenarPorAlarma(t *testing.T) {
	s := func(v string) *string { return &v }
	filas := []filaAlarma{
		{AlarmaID: "gcal:r404:1", Titulo: nil},
		{AlarmaID: "a9", Titulo: nil},
		{AlarmaID: "a3", Titulo: s("Cena"), Ignoradas: 2},
		{AlarmaID: "a1", Titulo: s("Agua"), Ignoradas: 2, Atencion: true},
		{AlarmaID: "a2", Titulo: s("Bicicleta"), Ignoradas: 3, Atencion: true},
		{AlarmaID: "b1", Titulo: s("Planificación")},
		{AlarmaID: "b0", Titulo: s("Pastilla")},
		{AlarmaID: "b2", Titulo: s("Pastilla")},
	}
	ordenarPorAlarma(filas)
	var got []string
	for _, f := range filas {
		got = append(got, f.AlarmaID)
	}
	want := []string{"a2", "a1", "a3", "b0", "b2", "b1", "a9", "gcal:r404:1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestResumirAlarmas(t *testing.T) {
	loc := mustLoc(t, "America/La_Paz")
	s := ventana(mustFecha(t, "2026-11-23"), loc)
	mk := func(id, at, resultado string, seg, posp int) disparo {
		return disparo{alarmaID: id, disparadaAt: mustTime(t, at), resultado: resultado, segundos: seg, vecesPospuesta: posp}
	}
	ds := []disparo{
		mk("a1", "2026-11-23T03:59:00Z", "ignorada", 120, 0), // previous week
		mk("a1", "2026-11-23T04:00:00Z", "hecho", 4, 0),
		mk("a1", "2026-11-24T12:00:00Z", "ignorada", 120, 0),
		mk("a2", "2026-11-25T12:00:00Z", "pospuesta", 20, 1), // snoozed, never rang again
		mk("a2", "2026-11-26T12:00:00Z", "", 0, 0),           // still ringing
		mk("a2", "2026-11-27T12:00:00Z", "hecho", 15, 2),
		mk("a3", "2026-11-30T04:00:00Z", "hecho", 1, 0), // next week
	}
	got := resumirAlarmas(ds, s, func(string) etiqueta { return etiqueta{} })
	if got.Disparos != 5 || got.Hecho != 2 || got.Ignoradas != 1 || got.SinRespuesta != 2 || got.Pospuestas != 2 {
		t.Fatalf("totals = %+v", got)
	}
	if got.Hecho+got.Ignoradas+got.SinRespuesta != got.Disparos {
		t.Fatalf("hecho + ignoradas + sin_respuesta != disparos: %+v", got)
	}
	if got.MedianaSegundos == nil || *got.MedianaSegundos != 9.5 {
		t.Fatalf("mediana = %v", got.MedianaSegundos)
	}
	if len(got.PorAlarma) != 2 || got.PorAlarma[0].AlarmaID != "a1" || got.PorAlarma[1].AlarmaID != "a2" {
		t.Fatalf("por_alarma = %+v", got.PorAlarma)
	}
	empty := resumirAlarmas(nil, s, func(string) etiqueta { return etiqueta{} })
	if empty.PorAlarma == nil || empty.MedianaSegundos != nil {
		t.Fatalf("empty week must give [] and null: %+v", empty)
	}
}
