package alarmas

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"cauce/server/internal/core/event"
	"cauce/server/internal/core/projection"
)

// HistorialDisparos is P4: one row per fired occurrence (alarma_id,
// programada_para), newest first, with what was done and how long it took
// (SPEC section 4 P4).
type HistorialDisparos struct{}

func (HistorialDisparos) Key() string { return "alarmas.historial_disparos" }

type disparoHistorial struct {
	AlarmaID       string  `json:"alarma_id"`
	Titulo         *string `json:"titulo"`
	ProgramadaPara string  `json:"programada_para"`
	DisparadaAt    string  `json:"disparada_at"`
	Resultado      *string `json:"resultado"`
	AtendidaAt     *string `json:"atendida_at"`
	Segundos       *int    `json:"segundos"`
	VecesPospuesta int     `json:"veces_pospuesta"`
}

// ocurrencia gathers the firing and answer events of one occurrence.
type ocurrencia struct {
	alarmaID   string
	programada string
	disparos   []time.Time
	// ultima is the last alarma_atendida by ts (ties: later in input).
	ultima      *time.Time
	accion      string
	pospuestasN map[int]bool
}

const defaultHistorialLimit = 50

func (HistorialDisparos) Run(events []event.Envelope, params projection.Params) (any, error) {
	desde, err := historialDesde(params)
	if err != nil {
		return nil, err
	}
	filtro, filtrar, err := params.String("alarma_id")
	if err != nil {
		return nil, err
	}
	limit, err := historialLimit(params)
	if err != nil {
		return nil, err
	}
	ix, err := indexar(events)
	if err != nil {
		return nil, err
	}

	ocurrencias := map[[2]string]*ocurrencia{}
	get := func(alarmaID, programada string) *ocurrencia {
		key := [2]string{alarmaID, programada}
		o := ocurrencias[key]
		if o == nil {
			o = &ocurrencia{alarmaID: alarmaID, programada: programada, pospuestasN: map[int]bool{}}
			ocurrencias[key] = o
		}
		return o
	}
	type tituloTS struct {
		titulo string
		ts     time.Time
	}
	reuniones := map[string]tituloTS{}

	for _, ev := range events {
		switch ev.Type {
		case "alarma_disparada", "alarma_atendida":
			if ev.V != 1 {
				continue
			}
			var p struct {
				AlarmaID   string `json:"alarma_id"`
				Programada string `json:"programada_para"`
				Accion     string `json:"accion"`
				PospuestaN *int   `json:"pospuesta_n"`
			}
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				return nil, fmt.Errorf("event %s: %w", ev.ID, err)
			}
			if filtrar && p.AlarmaID != filtro {
				continue
			}
			ts, err := time.Parse(time.RFC3339, ev.TS)
			if err != nil {
				return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
			}
			o := get(p.AlarmaID, p.Programada)
			if ev.Type == "alarma_disparada" {
				o.disparos = append(o.disparos, ts)
				continue
			}
			if o.ultima == nil || !ts.Before(*o.ultima) {
				t := ts
				o.ultima = &t
				o.accion = p.Accion
			}
			if p.Accion == "pospuesta" && p.PospuestaN != nil {
				o.pospuestasN[*p.PospuestaN] = true
			}
		case "reunion_sincronizada":
			if ev.V != 1 {
				continue
			}
			var p struct {
				ReunionID string `json:"reunion_id"`
				Titulo    string `json:"titulo"`
			}
			if err := json.Unmarshal(ev.Payload, &p); err != nil {
				return nil, fmt.Errorf("event %s: %w", ev.ID, err)
			}
			ts, err := time.Parse(time.RFC3339, ev.TS)
			if err != nil {
				return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
			}
			if prev, ok := reuniones[p.ReunionID]; !ok || !ts.Before(prev.ts) {
				reuniones[p.ReunionID] = tituloTS{titulo: p.Titulo, ts: ts}
			}
		}
	}

	type fila struct {
		row         disparoHistorial
		disparadaAt time.Time
	}
	filas := []fila{}
	for _, o := range ocurrencias {
		if len(o.disparos) == 0 {
			continue
		}
		sort.Slice(o.disparos, func(i, j int) bool { return o.disparos[i].Before(o.disparos[j]) })
		first := o.disparos[0]
		if first.Before(desde) {
			continue
		}
		row := disparoHistorial{
			AlarmaID:       o.alarmaID,
			ProgramadaPara: o.programada,
			DisparadaAt:    first.UTC().Format(time.RFC3339),
			VecesPospuesta: len(o.pospuestasN),
		}
		if reunionID, ok := strings.CutPrefix(o.alarmaID, "gcal:"); ok {
			if r, ok := reuniones[reunionID]; ok {
				t := r.titulo
				row.Titulo = &t
			}
		} else if st, ok := ix.estados[o.alarmaID]; ok {
			t := st.Titulo
			row.Titulo = &t
		}
		if o.ultima != nil && !o.disparos[len(o.disparos)-1].After(*o.ultima) {
			accion := o.accion
			at := o.ultima.UTC().Format(time.RFC3339)
			row.Resultado = &accion
			row.AtendidaAt = &at
			// Latest firing at or before the answer: every firing is, since
			// none is after it (checked above).
			last := o.disparos[len(o.disparos)-1]
			secs := int(o.ultima.Sub(last) / time.Second)
			row.Segundos = &secs
		}
		filas = append(filas, fila{row: row, disparadaAt: first})
	}
	sort.Slice(filas, func(i, j int) bool {
		a, b := filas[i], filas[j]
		if !a.disparadaAt.Equal(b.disparadaAt) {
			return a.disparadaAt.After(b.disparadaAt)
		}
		if a.row.AlarmaID != b.row.AlarmaID {
			return a.row.AlarmaID < b.row.AlarmaID
		}
		return a.row.ProgramadaPara < b.row.ProgramadaPara
	})
	if len(filas) > limit {
		filas = filas[:limit]
	}
	out := make([]disparoHistorial, len(filas))
	for i, f := range filas {
		out[i] = f.row
	}
	return out, nil
}

// historialDesde is params.desde, or now minus 7 days when it is absent.
func historialDesde(params projection.Params) (time.Time, error) {
	text, ok, err := params.String("desde")
	if err != nil {
		return time.Time{}, err
	}
	if ok && text != "" {
		t, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return time.Time{}, fmt.Errorf("param %q: %w", "desde", err)
		}
		return t, nil
	}
	now, err := params.Now(time.Time{})
	if err != nil {
		return time.Time{}, err
	}
	return now.Add(-7 * 24 * time.Hour), nil
}

// historialLimit is params.limit (a JSON number, or text as it arrives over
// HTTP), default 50, at least 1.
func historialLimit(params projection.Params) (int, error) {
	raw, ok := params["limit"]
	if !ok {
		return defaultHistorialLimit, nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		var text string
		if json.Unmarshal(raw, &text) != nil {
			return 0, fmt.Errorf("param %q must be an integer", "limit")
		}
		if n, err = strconv.Atoi(strings.TrimSpace(text)); err != nil {
			return 0, fmt.Errorf("param %q must be an integer", "limit")
		}
	}
	if n < 1 {
		return 0, fmt.Errorf("param %q must be at least 1", "limit")
	}
	return n, nil
}
