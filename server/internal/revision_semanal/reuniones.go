package revision_semanal

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"cauce/server/internal/core/event"
)

// reunion is the vigente state of one meeting occurrence that counts (SPEC
// section 4, "Reuniones"): own calendar, timed, confirmed, not declined and
// not deleted at the source.
type reunion struct {
	id     string
	inicio time.Time
	fin    time.Time
}

// reunionesQueCuentan folds reunion_sincronizada and
// reunion_eliminada_en_origen (v1) to the last state per reunion_id by ts
// (ties: later in input) and keeps the ones that count, whatever their date.
// Passing into the past never removes a meeting (2.8).
func reunionesQueCuentan(events []event.Envelope) ([]reunion, error) {
	type estado struct {
		ts      time.Time
		cuenta  bool
		reunion reunion
	}
	estados := map[string]*estado{}
	for _, ev := range events {
		if ev.V != 1 || (ev.Type != "reunion_sincronizada" && ev.Type != "reunion_eliminada_en_origen") {
			continue
		}
		var p struct {
			ReunionID  string  `json:"reunion_id"`
			Cuenta     string  `json:"cuenta"`
			Calendario *string `json:"calendario"`
			Inicio     string  `json:"inicio"`
			Fin        string  `json:"fin"`
			TodoElDia  bool    `json:"todo_el_dia"`
			Estado     string  `json:"estado"`
			Respuesta  string  `json:"respuesta"`
		}
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return nil, fmt.Errorf("event %s: %w", ev.ID, err)
		}
		if p.ReunionID == "" {
			return nil, fmt.Errorf("event %s: missing reunion_id", ev.ID)
		}
		ts, err := time.Parse(time.RFC3339, ev.TS)
		if err != nil {
			return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
		}
		if prev := estados[p.ReunionID]; prev != nil && ts.Before(prev.ts) {
			continue
		}
		st := &estado{ts: ts}
		estados[p.ReunionID] = st
		if ev.Type == "reunion_eliminada_en_origen" {
			continue
		}
		inicio, err := time.Parse(time.RFC3339, p.Inicio)
		if err != nil {
			return nil, fmt.Errorf("event %s: inicio: %w", ev.ID, err)
		}
		fin, err := time.Parse(time.RFC3339, p.Fin)
		if err != nil {
			return nil, fmt.Errorf("event %s: fin: %w", ev.ID, err)
		}
		propio := p.Calendario == nil || *p.Calendario == p.Cuenta
		st.cuenta = propio && !p.TodoElDia && p.Estado == "confirmada" && p.Respuesta != "rechazada"
		st.reunion = reunion{id: p.ReunionID, inicio: inicio, fin: fin}
	}
	out := []reunion{}
	for _, st := range estados {
		if st.cuenta {
			out = append(out, st.reunion)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].inicio.Equal(out[j].inicio) {
			return out[i].inicio.Before(out[j].inicio)
		}
		return out[i].id < out[j].id
	})
	return out, nil
}

// minutos is the duration in whole minutes (truncated), 0 when fin <= inicio.
func (r reunion) minutos() int {
	if !r.fin.After(r.inicio) {
		return 0
	}
	return int(r.fin.Sub(r.inicio) / time.Minute)
}

type dia struct {
	Fecha    string `json:"fecha"`
	Cantidad int    `json:"cantidad"`
	Minutos  int    `json:"minutos"`
}

type resumenReuniones struct {
	Cantidad int   `json:"cantidad"`
	Minutos  int   `json:"minutos"`
	Solapes  int   `json:"solapes"`
	PorDia   []dia `json:"por_dia"`
}

// resumirReuniones tallies the meetings that start in week s, by local day of
// their start (SPEC P1 `reuniones`).
func resumirReuniones(rs []reunion, s semana, loc *time.Location) resumenReuniones {
	out := resumenReuniones{PorDia: make([]dia, 7)}
	for i := range out.PorDia {
		out.PorDia[i].Fecha = formatFecha(s.lunes.AddDate(0, 0, i))
	}
	var deLaSemana []reunion
	for _, r := range rs {
		if !s.contiene(r.inicio) {
			continue
		}
		deLaSemana = append(deLaSemana, r)
		m := r.minutos()
		out.Cantidad++
		out.Minutos += m
		i := int(fechaLocal(r.inicio, loc).Sub(s.lunes) / (24 * time.Hour))
		if i >= 0 && i < 7 { // always true for an instant inside the week
			out.PorDia[i].Cantidad++
			out.PorDia[i].Minutos += m
		}
	}
	out.Solapes = contarSolapes(deLaSemana)
	return out
}

// contarSolapes counts distinct pairs {a, b} with a.inicio < b.fin and
// b.inicio < a.fin: back-to-back meetings do not overlap.
func contarSolapes(rs []reunion) int {
	n := 0
	for i := range rs {
		for j := i + 1; j < len(rs); j++ {
			if rs[i].inicio.Before(rs[j].fin) && rs[j].inicio.Before(rs[i].fin) {
				n++
			}
		}
	}
	return n
}
