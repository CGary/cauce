package revision_semanal

import (
	"encoding/json"
	"testing"
	"time"

	"cauce/server/internal/core/projection"
)

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func mustFecha(t *testing.T, s string) time.Time {
	t.Helper()
	f, err := parseFecha(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestLunes(t *testing.T) {
	tests := []struct{ in, want string }{
		{"2026-11-23", "2026-11-23"}, // Monday stays
		{"2026-11-26", "2026-11-23"}, // Thursday
		{"2026-11-29", "2026-11-23"}, // Sunday belongs to the week before the next Monday
		{"2026-11-30", "2026-11-30"},
		{"2027-01-01", "2026-12-28"}, // across a year boundary
		{"2028-03-01", "2028-02-28"}, // across a leap February
	}
	for _, tc := range tests {
		if got := formatFecha(lunes(mustFecha(t, tc.in))); got != tc.want {
			t.Errorf("lunes(%s) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func TestVentana(t *testing.T) {
	tests := []struct {
		name, tz, lunes, desde, hasta string
		horas                         float64
	}{
		{"La Paz, no DST", "America/La_Paz", "2026-11-23", "2026-11-23T04:00:00Z", "2026-11-30T04:00:00Z", 168},
		{"UTC", "UTC", "2026-11-23", "2026-11-23T00:00:00Z", "2026-11-30T00:00:00Z", 168},
		{"Madrid, DST ends", "Europe/Madrid", "2026-10-19", "2026-10-18T22:00:00Z", "2026-10-25T23:00:00Z", 169},
		{"Madrid, DST starts", "Europe/Madrid", "2026-03-23", "2026-03-22T23:00:00Z", "2026-03-29T22:00:00Z", 167},
		// Asunción jumped from 00:00 to 01:00 on 2023-10-01 (a Sunday); the
		// Monday midnight right after is ordinary.
		{"Asunción, DST at midnight", "America/Asuncion", "2023-09-25", "2023-09-25T04:00:00Z", "2023-10-02T03:00:00Z", 167},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := ventana(mustFecha(t, tc.lunes), mustLoc(t, tc.tz))
			if got := formatTS(s.desde); got != tc.desde {
				t.Errorf("desde = %s, want %s", got, tc.desde)
			}
			if got := formatTS(s.hasta); got != tc.hasta {
				t.Errorf("hasta = %s, want %s", got, tc.hasta)
			}
			if got := s.hasta.Sub(s.desde).Hours(); got != tc.horas {
				t.Errorf("week lasts %v h, want %v", got, tc.horas)
			}
		})
	}
}

func TestMedianocheLocalInexistente(t *testing.T) {
	// Asunción 2023-10-01: 00:00 does not exist (00:00 -> 01:00). The RFC 5545
	// rule uses the offset before the gap (-04:00): 04:00Z, which is 01:00 local.
	got := medianocheLocal(mustFecha(t, "2023-10-01"), mustLoc(t, "America/Asuncion"))
	if want := "2023-10-01T04:00:00Z"; formatTS(got) != want {
		t.Fatalf("medianocheLocal = %s, want %s", formatTS(got), want)
	}
}

func TestContiene(t *testing.T) {
	s := ventana(mustFecha(t, "2026-11-23"), mustLoc(t, "America/La_Paz"))
	tests := []struct {
		at   string
		want bool
	}{
		{"2026-11-23T03:59:59Z", false}, // Sunday 23:59:59 local
		{"2026-11-23T04:00:00Z", true},  // Monday 00:00 local, inclusive
		{"2026-11-30T03:59:59Z", true},
		{"2026-11-30T04:00:00Z", false}, // next Monday 00:00, exclusive
	}
	for _, tc := range tests {
		if got := s.contiene(mustTime(t, tc.at)); got != tc.want {
			t.Errorf("contiene(%s) = %v, want %v", tc.at, got, tc.want)
		}
	}
	if got := formatFecha(s.anterior(mustLoc(t, "America/La_Paz")).lunes); got != "2026-11-16" {
		t.Errorf("anterior = %s", got)
	}
}

func TestLunesPedido(t *testing.T) {
	loc := mustLoc(t, "America/La_Paz")
	tests := []struct {
		name, semana, now, want string
		wantErr                 bool
	}{
		{name: "default from now", now: "2026-11-28T15:00:00Z", want: "2026-11-23"},
		{name: "now is Monday 00:30 UTC but Sunday local", now: "2026-11-30T00:30:00Z", want: "2026-11-23"},
		{name: "empty semana means default", semana: `""`, now: "2026-11-28T15:00:00Z", want: "2026-11-23"},
		{name: "mid-week date", semana: `"2026-11-26"`, now: "2026-12-09T15:00:00Z", want: "2026-11-23"},
		{name: "bad date", semana: `"2026-13-01"`, now: "2026-11-28T15:00:00Z", wantErr: true},
		{name: "not a string", semana: `20261123`, now: "2026-11-28T15:00:00Z", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			params := projection.Params{}
			if tc.semana != "" {
				params["semana"] = json.RawMessage(tc.semana)
			}
			got, err := lunesPedido(params, mustTime(t, tc.now), loc)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("want error, got %s", formatFecha(got))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if formatFecha(got) != tc.want {
				t.Fatalf("got %s, want %s", formatFecha(got), tc.want)
			}
		})
	}
}

func TestLocation(t *testing.T) {
	tests := []struct {
		name    string
		params  projection.Params
		wantErr bool
	}{
		{"valid", projection.Params{"tz": json.RawMessage(`"America/La_Paz"`)}, false},
		{"missing", projection.Params{}, true},
		{"empty", projection.Params{"tz": json.RawMessage(`""`)}, true},
		{"unknown", projection.Params{"tz": json.RawMessage(`"Mars/Olympus"`)}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := location(tc.params)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
