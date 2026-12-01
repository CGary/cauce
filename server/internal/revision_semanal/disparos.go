package revision_semanal

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"cauce/server/internal/core/event"
)

// disparo is one fired occurrence (alarma_id, programada_para), read exactly
// like alarmas P4 historial_disparos (SPEC section 4, "Disparos").
type disparo struct {
	alarmaID    string
	programada  string
	disparadaAt time.Time
	// resultado is "" when there is no answer yet (P4 `resultado: null`).
	resultado      string
	segundos       int // meaningful only when resultado != ""
	vecesPospuesta int
}

type ocurrencia struct {
	disparos    []time.Time
	ultima      *time.Time // last alarma_atendida by ts (ties: later in input)
	accion      string
	pospuestasN map[int]bool
}

// emparejarDisparos pairs alarma_disparada and alarma_atendida (v1) per
// occurrence. Occurrences without any alarma_disparada are dropped.
func emparejarDisparos(events []event.Envelope) ([]disparo, error) {
	type key struct{ alarmaID, programada string }
	ocs := map[key]*ocurrencia{}
	for _, ev := range events {
		if ev.V != 1 || (ev.Type != "alarma_disparada" && ev.Type != "alarma_atendida") {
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
		ts, err := time.Parse(time.RFC3339, ev.TS)
		if err != nil {
			return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
		}
		k := key{p.AlarmaID, p.Programada}
		o := ocs[k]
		if o == nil {
			o = &ocurrencia{pospuestasN: map[int]bool{}}
			ocs[k] = o
		}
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
	}

	out := make([]disparo, 0, len(ocs))
	for k, o := range ocs {
		if len(o.disparos) == 0 {
			continue
		}
		sort.Slice(o.disparos, func(i, j int) bool { return o.disparos[i].Before(o.disparos[j]) })
		d := disparo{
			alarmaID:       k.alarmaID,
			programada:     k.programada,
			disparadaAt:    o.disparos[0],
			vecesPospuesta: len(o.pospuestasN),
		}
		last := o.disparos[len(o.disparos)-1]
		if o.ultima != nil && !last.After(*o.ultima) {
			d.resultado = o.accion
			d.segundos = int(o.ultima.Sub(last) / time.Second)
		}
		out = append(out, d)
	}
	// Map iteration order is random; keep the result deterministic.
	sort.Slice(out, func(i, j int) bool {
		if !out[i].disparadaAt.Equal(out[j].disparadaAt) {
			return out[i].disparadaAt.Before(out[j].disparadaAt)
		}
		if out[i].alarmaID != out[j].alarmaID {
			return out[i].alarmaID < out[j].alarmaID
		}
		return out[i].programada < out[j].programada
	})
	return out, nil
}

// etiqueta is the title and type shown for an alarma_id; nil means unknown.
type etiqueta struct {
	titulo *string
	tipo   *string
}

// etiquetas resolves titles and types: own alarms from their vigente state
// (alarma_creada / alarma_modificada v2 and v3, last by ts), `gcal:` entries
// from the last reunion_sincronizada of that reunion_id, always tipo reunion.
func etiquetas(events []event.Envelope) (func(alarmaID string) etiqueta, error) {
	type estado struct {
		titulo, tipo string
		ts           time.Time
	}
	alarmas := map[string]estado{}
	reuniones := map[string]estado{}
	for _, ev := range events {
		var target map[string]estado
		var id string
		var p struct {
			AlarmaID  string `json:"alarma_id"`
			ReunionID string `json:"reunion_id"`
			Titulo    string `json:"titulo"`
			Tipo      string `json:"tipo"`
		}
		switch {
		case (ev.Type == "alarma_creada" || ev.Type == "alarma_modificada") && (ev.V == 2 || ev.V == 3):
			target = alarmas
		case ev.Type == "reunion_sincronizada" && ev.V == 1:
			target = reuniones
		default:
			continue
		}
		if err := json.Unmarshal(ev.Payload, &p); err != nil {
			return nil, fmt.Errorf("event %s: %w", ev.ID, err)
		}
		ts, err := time.Parse(time.RFC3339, ev.TS)
		if err != nil {
			return nil, fmt.Errorf("event %s: ts: %w", ev.ID, err)
		}
		id = p.AlarmaID
		if ev.Type == "reunion_sincronizada" {
			id = p.ReunionID
		}
		if prev, ok := target[id]; !ok || !ts.Before(prev.ts) {
			target[id] = estado{titulo: p.Titulo, tipo: p.Tipo, ts: ts}
		}
	}
	reunionTipo := "reunion"
	return func(alarmaID string) etiqueta {
		if reunionID, ok := strings.CutPrefix(alarmaID, "gcal:"); ok {
			e := etiqueta{tipo: &reunionTipo}
			if r, ok := reuniones[reunionID]; ok {
				t := r.titulo
				e.titulo = &t
			}
			return e
		}
		if a, ok := alarmas[alarmaID]; ok {
			t, ty := a.titulo, a.tipo
			return etiqueta{titulo: &t, tipo: &ty}
		}
		return etiqueta{}
	}, nil
}

type filaAlarma struct {
	AlarmaID        string   `json:"alarma_id"`
	Titulo          *string  `json:"titulo"`
	Tipo            *string  `json:"tipo"`
	Disparos        int      `json:"disparos"`
	Hecho           int      `json:"hecho"`
	Ignoradas       int      `json:"ignoradas"`
	MedianaSegundos *float64 `json:"mediana_segundos"`
	Atencion        bool     `json:"atencion"`
}

type resumenAlarmas struct {
	Disparos        int          `json:"disparos"`
	Hecho           int          `json:"hecho"`
	Ignoradas       int          `json:"ignoradas"`
	SinRespuesta    int          `json:"sin_respuesta"`
	Pospuestas      int          `json:"pospuestas"`
	MedianaSegundos *float64     `json:"mediana_segundos"`
	PorAlarma       []filaAlarma `json:"por_alarma"`
}

// conteo is the per-group tally behind both the week total and each row.
type conteo struct {
	disparos, hecho, ignoradas, sinRespuesta, pospuestas int
	segundosHecho                                        []int
}

func (c *conteo) sumar(d disparo) {
	c.disparos++
	switch d.resultado {
	case "hecho":
		c.hecho++
		c.segundosHecho = append(c.segundosHecho, d.segundos)
	case "ignorada":
		c.ignoradas++
	default: // no answer yet, or a snooze that never rang again
		c.sinRespuesta++
	}
	if d.vecesPospuesta >= 1 {
		c.pospuestas++
	}
}

// resumirAlarmas tallies the occurrences of week s (SPEC P1 `alarmas`).
func resumirAlarmas(disparos []disparo, s semana, etiquetaDe func(string) etiqueta) resumenAlarmas {
	var total conteo
	porAlarma := map[string]*conteo{}
	for _, d := range disparos {
		if !s.contiene(d.disparadaAt) {
			continue
		}
		total.sumar(d)
		c := porAlarma[d.alarmaID]
		if c == nil {
			c = &conteo{}
			porAlarma[d.alarmaID] = c
		}
		c.sumar(d)
	}
	filas := make([]filaAlarma, 0, len(porAlarma))
	for id, c := range porAlarma {
		e := etiquetaDe(id)
		filas = append(filas, filaAlarma{
			AlarmaID: id, Titulo: e.titulo, Tipo: e.tipo,
			Disparos: c.disparos, Hecho: c.hecho, Ignoradas: c.ignoradas,
			MedianaSegundos: mediana(c.segundosHecho),
			Atencion:        pideAtencion(c.ignoradas, c.disparos),
		})
	}
	ordenarPorAlarma(filas)
	return resumenAlarmas{
		Disparos: total.disparos, Hecho: total.hecho, Ignoradas: total.ignoradas,
		SinRespuesta: total.sinRespuesta, Pospuestas: total.pospuestas,
		MedianaSegundos: mediana(total.segundosHecho),
		PorAlarma:       filas,
	}
}

// pideAtencion: ignored at least twice and at least half of its rings (2.5).
func pideAtencion(ignoradas, disparos int) bool {
	return ignoradas >= 2 && 2*ignoradas >= disparos
}

// mediana of xs; the mean of the two middle values for an even count; nil
// for none.
func mediana(xs []int) *float64 {
	if len(xs) == 0 {
		return nil
	}
	s := append([]int(nil), xs...)
	sort.Ints(s)
	n := len(s)
	var m float64
	if n%2 == 1 {
		m = float64(s[n/2])
	} else {
		m = float64(s[n/2-1]+s[n/2]) / 2
	}
	return &m
}

// ordenarPorAlarma: atencion first, then ignoradas desc, then titulo asc
// (nil last), then alarma_id asc. Strings compare bytewise (code point order
// for UTF-8), no locale.
func ordenarPorAlarma(filas []filaAlarma) {
	sort.Slice(filas, func(i, j int) bool {
		a, b := filas[i], filas[j]
		if a.Atencion != b.Atencion {
			return a.Atencion
		}
		if a.Ignoradas != b.Ignoradas {
			return a.Ignoradas > b.Ignoradas
		}
		switch {
		case a.Titulo != nil && b.Titulo == nil:
			return true
		case a.Titulo == nil && b.Titulo != nil:
			return false
		case a.Titulo != nil && *a.Titulo != *b.Titulo:
			return *a.Titulo < *b.Titulo
		}
		return a.AlarmaID < b.AlarmaID
	})
}
