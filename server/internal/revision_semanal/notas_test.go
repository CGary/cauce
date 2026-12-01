package revision_semanal

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"cauce/server/internal/core/event"
	"cauce/server/internal/core/projection"
)

func registrada(id, ts, semana, nota string) event.Envelope {
	return ev(id, "revision_semanal_registrada", 1, ts, fmt.Sprintf(`{"semana":%q,"nota":%q}`, semana, nota))
}

func TestNotasPorSemana(t *testing.T) {
	tests := []struct {
		name   string
		events []event.Envelope
		want   map[string]string
	}{
		{"newest ts wins", []event.Envelope{
			registrada("1", "2026-11-29T20:00:00Z", "2026-11-23", "primera"),
			registrada("2", "2026-11-29T21:00:00Z", "2026-11-23", "corregida"),
		}, map[string]string{"2026-11-23": "corregida"}},
		{"older ts arriving later does not win", []event.Envelope{
			registrada("1", "2026-11-29T21:00:00Z", "2026-11-23", "corregida"),
			registrada("2", "2026-11-29T19:00:00Z", "2026-11-23", "vieja"),
		}, map[string]string{"2026-11-23": "corregida"}},
		{"equal ts: later in input wins", []event.Envelope{
			registrada("1", "2026-11-29T21:00:00Z", "2026-11-23", "a"),
			registrada("2", "2026-11-29T21:00:00Z", "2026-11-23", "b"),
		}, map[string]string{"2026-11-23": "b"}},
		{"any day is normalised to its Monday", []event.Envelope{
			registrada("1", "2026-11-22T22:00:00Z", "2026-11-18", "miércoles"),
		}, map[string]string{"2026-11-16": "miércoles"}},
		{"empty note is kept", []event.Envelope{
			registrada("1", "2026-11-28T14:00:00Z", "2026-11-23", ""),
		}, map[string]string{"2026-11-23": ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := notasPorSemana(tc.events)
			if err != nil {
				t.Fatal(err)
			}
			flat := map[string]string{}
			for k, n := range got {
				flat[k] = n.texto
			}
			if !reflect.DeepEqual(flat, tc.want) {
				t.Fatalf("got %v, want %v", flat, tc.want)
			}
		})
	}
	if _, err := notasPorSemana([]event.Envelope{registrada("1", "2026-11-28T14:00:00Z", "no-date", "")}); err == nil {
		t.Fatal("want error for a semana that is not a date")
	}
}

func TestParamLimit(t *testing.T) {
	tests := []struct {
		raw     string // "" = absent
		want    int
		wantErr bool
	}{
		{"", 12, false},
		{`2`, 2, false},
		{`"3"`, 3, false}, // over HTTP every query value is a string
		{`" 4 "`, 4, false},
		{`0`, 0, true},
		{`"-1"`, 0, true},
		{`"x"`, 0, true},
		{`1.5`, 0, true},
	}
	for _, tc := range tests {
		params := projection.Params{}
		if tc.raw != "" {
			params["limit"] = json.RawMessage(tc.raw)
		}
		got, err := paramLimit(params, 12)
		if (err != nil) != tc.wantErr || (!tc.wantErr && got != tc.want) {
			t.Errorf("limit %s: got %d, %v", tc.raw, got, err)
		}
	}
}
