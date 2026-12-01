package revision_semanal

import (
	"fmt"
	"reflect"
	"testing"

	"cauce/server/internal/core/event"
)

func sincronizada(id, rid, ts, inicio, fin, extra string) event.Envelope {
	return ev(id, "reunion_sincronizada", 1, ts, fmt.Sprintf(
		`{"reunion_id":%q,"serie_id":"s","cuenta":"yo@example.com","titulo":"t","inicio":%q,"fin":%q,`+
			`"todo_el_dia":false,"recordatorio_min":null,"estado":"confirmada","respuesta":"aceptada"%s}`,
		rid, inicio, fin, extra))
}

func eliminada(id, rid, ts string) event.Envelope {
	return ev(id, "reunion_eliminada_en_origen", 1, ts, fmt.Sprintf(`{"reunion_id":%q}`, rid))
}

func TestReunionesQueCuentan(t *testing.T) {
	const (
		ts  = "2026-11-20T10:00:00Z"
		ini = "2026-11-24T14:00:00Z"
		fin = "2026-11-24T15:00:00Z"
	)
	tests := []struct {
		name   string
		events []event.Envelope
		want   []string
	}{
		{"own, no calendario", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, "")}, []string{"r1"}},
		{"own, calendario == cuenta", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"calendario":"yo@example.com"`)}, []string{"r1"}},
		{"colleague calendar", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"calendario":"colega@example.com"`)}, []string{}},
		// Duplicate keys: encoding/json keeps the last one, which overrides the default.
		{"all day", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"todo_el_dia":true`)}, []string{}},
		{"cancelled", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"estado":"cancelada"`)}, []string{}},
		{"declined", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"respuesta":"rechazada"`)}, []string{}},
		{"tentative counts", []event.Envelope{sincronizada("1", "r1", ts, ini, fin, `,"respuesta":"tentativa"`)}, []string{"r1"}},
		{"deleted", []event.Envelope{
			sincronizada("1", "r1", ts, ini, fin, ""),
			eliminada("2", "r1", "2026-11-21T10:00:00Z"),
		}, []string{}},
		{"deleted then synced again", []event.Envelope{
			sincronizada("1", "r1", ts, ini, fin, ""),
			eliminada("2", "r1", "2026-11-21T10:00:00Z"),
			sincronizada("3", "r1", "2026-11-22T10:00:00Z", ini, fin, ""),
		}, []string{"r1"}},
		{"stale deletion arriving later does not win", []event.Envelope{
			sincronizada("1", "r1", "2026-11-24T10:00:00Z", ini, fin, ""),
			eliminada("2", "r1", "2026-11-22T10:00:00Z"),
		}, []string{"r1"}},
		{"declined later wins over accepted", []event.Envelope{
			sincronizada("1", "r1", ts, ini, fin, ""),
			sincronizada("2", "r1", "2026-11-21T10:00:00Z", ini, fin, `,"respuesta":"rechazada"`),
		}, []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rs, err := reunionesQueCuentan(tc.events)
			if err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, r := range rs {
				got = append(got, r.id)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReunionMovidaUsaElUltimoHorario(t *testing.T) {
	rs, err := reunionesQueCuentan([]event.Envelope{
		sincronizada("1", "r1", "2026-11-23T10:00:00Z", "2026-11-25T14:00:00Z", "2026-11-25T15:30:00Z", ""),
		sincronizada("2", "r1", "2026-11-20T10:00:00Z", "2026-11-24T14:00:00Z", "2026-11-24T15:00:00Z", ""),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 1 || formatTS(rs[0].inicio) != "2026-11-25T14:00:00Z" || rs[0].minutos() != 90 {
		t.Fatalf("got %+v", rs)
	}
}

func TestMinutos(t *testing.T) {
	tests := []struct {
		ini, fin string
		want     int
	}{
		{"2026-11-24T14:00:00Z", "2026-11-24T15:00:00Z", 60},
		{"2026-11-24T14:00:00Z", "2026-11-24T14:00:59Z", 0}, // truncated
		{"2026-11-24T14:00:00Z", "2026-11-24T14:00:00Z", 0},
		{"2026-11-24T14:00:00Z", "2026-11-24T13:00:00Z", 0}, // fin before inicio
	}
	for _, tc := range tests {
		r := reunion{inicio: mustTime(t, tc.ini), fin: mustTime(t, tc.fin)}
		if got := r.minutos(); got != tc.want {
			t.Errorf("minutos(%s..%s) = %d, want %d", tc.ini, tc.fin, got, tc.want)
		}
	}
}

func TestContarSolapes(t *testing.T) {
	r := func(ini, fin string) reunion {
		return reunion{inicio: mustTime(t, "2026-11-26T"+ini+":00Z"), fin: mustTime(t, "2026-11-26T"+fin+":00Z")}
	}
	tests := []struct {
		name string
		rs   []reunion
		want int
	}{
		{"none", nil, 0},
		{"one", []reunion{r("14:00", "15:00")}, 0},
		{"back to back", []reunion{r("14:00", "15:00"), r("15:00", "16:00")}, 0},
		{"overlap", []reunion{r("14:00", "15:00"), r("14:30", "15:30")}, 1},
		{"contained", []reunion{r("14:00", "16:00"), r("14:30", "15:00")}, 1},
		{"three all overlapping", []reunion{r("14:00", "15:00"), r("14:30", "15:30"), r("14:45", "15:00")}, 3},
		{"chain", []reunion{r("14:00", "15:00"), r("14:30", "15:30"), r("15:15", "16:00")}, 2},
	}
	for _, tc := range tests {
		if got := contarSolapes(tc.rs); got != tc.want {
			t.Errorf("%s: contarSolapes = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestResumirReuniones(t *testing.T) {
	loc := mustLoc(t, "America/La_Paz")
	s := ventana(mustFecha(t, "2026-11-23"), loc)
	r := func(ini, fin string) reunion { return reunion{inicio: mustTime(t, ini), fin: mustTime(t, fin)} }
	rs := []reunion{
		r("2026-11-23T03:30:00Z", "2026-11-23T04:30:00Z"), // Sunday 23:30 local: previous week
		r("2026-11-23T04:00:00Z", "2026-11-23T04:45:00Z"), // Monday 00:00 local
		r("2026-11-30T03:30:00Z", "2026-11-30T04:30:00Z"), // Sunday 23:30, crosses midnight: all on Sunday
		r("2026-11-30T04:00:00Z", "2026-11-30T05:00:00Z"), // next week
	}
	got := resumirReuniones(rs, s, loc)
	want := resumenReuniones{Cantidad: 2, Minutos: 105, Solapes: 0, PorDia: []dia{
		{"2026-11-23", 1, 45}, {"2026-11-24", 0, 0}, {"2026-11-25", 0, 0}, {"2026-11-26", 0, 0},
		{"2026-11-27", 0, 0}, {"2026-11-28", 0, 0}, {"2026-11-29", 1, 60},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
