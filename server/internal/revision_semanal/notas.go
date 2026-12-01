package revision_semanal

import (
	"encoding/json"
	"fmt"
	"time"

	"cauce/server/internal/core/event"
)

// nota is the vigente review of one week.
type nota struct {
	texto string
	ts    time.Time
}

// notasPorSemana folds revision_semanal_registrada (v1) to the last event by
// ts per week (ties: later in input), keyed by the Monday of payload.semana
// as YYYY-MM-DD (any day is normalised to its Monday).
func notasPorSemana(events []event.Envelope) (map[string]nota, error) {
	out := map[string]nota{}
	for _, ev := range events {
		if ev.Type != "revision_semanal_registrada" || ev.V != 1 {
			continue
		}
		var p struct {
			Semana string `json:"semana"`
			Nota   string `json:"nota"`
		}
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return nil, fmt.Errorf("event %s: %w", ev.ID, err)
		}
		f, err := parseFecha(p.Semana)
		if err != nil {
			return nil, fmt.Errorf("event %s: semana: %w", ev.ID, err)
		}
		ts, err := time.Parse(time.RFC3339, ev.TS)
		if err != nil {
			return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
		}
		key := formatFecha(lunes(f))
		if prev, ok := out[key]; ok && ts.Before(prev.ts) {
			continue
		}
		out[key] = nota{texto: p.Nota, ts: ts}
	}
	return out, nil
}

func formatTS(t time.Time) string { return t.UTC().Format(time.RFC3339) }
