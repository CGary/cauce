// Package revision_semanal implements the server projections of the
// `revision_semanal` feature: P1 resumen_semana and P2 revisiones. They are
// pure (events, params) -> result: `now` and `tz` come in as params (SPEC
// schema/features/revision_semanal/SPEC.md section 4). It reads events of
// alarmas and calendario_google but imports neither: the ring pairing and the
// "own calendar" rule are repeated here, and fixture caso_14 proves the
// pairing agrees with alarmas P4.
package revision_semanal

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "time/tzdata" // the server image is FROM scratch: no system zoneinfo

	"cauce/server/internal/core/event"
	"cauce/server/internal/core/projection"
)

// Projections returns the read models for registration.
func Projections() []projection.Projection {
	return []projection.Projection{ResumenSemana{}, Revisiones{}}
}

// ResumenSemana is P1: one week of rings, meetings and reviews.
type ResumenSemana struct{}

func (ResumenSemana) Key() string { return "revision_semanal.resumen_semana" }

type anterior struct {
	Disparos          int `json:"disparos"`
	Ignoradas         int `json:"ignoradas"`
	ReunionesCantidad int `json:"reuniones_cantidad"`
	ReunionesMinutos  int `json:"reuniones_minutos"`
}

type notaOut struct {
	Texto        string `json:"texto"`
	RegistradaAt string `json:"registrada_at"`
}

type notaAnteriorOut struct {
	Semana       string `json:"semana"`
	Texto        string `json:"texto"`
	RegistradaAt string `json:"registrada_at"`
}

type resumenSemana struct {
	Semana       string           `json:"semana"`
	Desde        string           `json:"desde"`
	Hasta        string           `json:"hasta"`
	EnCurso      bool             `json:"en_curso"`
	Alarmas      resumenAlarmas   `json:"alarmas"`
	Reuniones    resumenReuniones `json:"reuniones"`
	Anterior     anterior         `json:"anterior"`
	Nota         *notaOut         `json:"nota"`
	NotaAnterior *notaAnteriorOut `json:"nota_anterior"`
}

func (ResumenSemana) Run(events []event.Envelope, params projection.Params) (any, error) {
	now, err := params.Now(time.Time{})
	if err != nil {
		return nil, err
	}
	loc, err := location(params)
	if err != nil {
		return nil, err
	}
	l, err := lunesPedido(params, now, loc)
	if err != nil {
		return nil, err
	}
	s := ventana(l, loc)
	prev := s.anterior(loc)

	disparos, err := emparejarDisparos(events)
	if err != nil {
		return nil, err
	}
	etiquetaDe, err := etiquetas(events)
	if err != nil {
		return nil, err
	}
	reuniones, err := reunionesQueCuentan(events)
	if err != nil {
		return nil, err
	}
	notas, err := notasPorSemana(events)
	if err != nil {
		return nil, err
	}

	alarmasPrev := resumirAlarmas(disparos, prev, etiquetaDe)
	reunionesPrev := resumirReuniones(reuniones, prev, loc)
	out := resumenSemana{
		Semana:    formatFecha(s.lunes),
		Desde:     formatTS(s.desde),
		Hasta:     formatTS(s.hasta),
		EnCurso:   s.contiene(now),
		Alarmas:   resumirAlarmas(disparos, s, etiquetaDe),
		Reuniones: resumirReuniones(reuniones, s, loc),
		Anterior: anterior{
			Disparos:          alarmasPrev.Disparos,
			Ignoradas:         alarmasPrev.Ignoradas,
			ReunionesCantidad: reunionesPrev.Cantidad,
			ReunionesMinutos:  reunionesPrev.Minutos,
		},
	}
	if n, ok := notas[formatFecha(s.lunes)]; ok {
		out.Nota = &notaOut{Texto: n.texto, RegistradaAt: formatTS(n.ts)}
	}
	if n, ok := notas[formatFecha(prev.lunes)]; ok {
		out.NotaAnterior = &notaAnteriorOut{Semana: formatFecha(prev.lunes), Texto: n.texto, RegistradaAt: formatTS(n.ts)}
	}
	return out, nil
}

// Revisiones is P2: the registered reviews, newest week first.
type Revisiones struct{}

func (Revisiones) Key() string { return "revision_semanal.revisiones" }

type revisionOut struct {
	Semana       string `json:"semana"`
	Nota         string `json:"nota"`
	RegistradaAt string `json:"registrada_at"`
}

const defaultRevisionesLimit = 12

func (Revisiones) Run(events []event.Envelope, params projection.Params) (any, error) {
	limit, err := paramLimit(params, defaultRevisionesLimit)
	if err != nil {
		return nil, err
	}
	notas, err := notasPorSemana(events)
	if err != nil {
		return nil, err
	}
	out := make([]revisionOut, 0, len(notas))
	for semana, n := range notas {
		out = append(out, revisionOut{Semana: semana, Nota: n.texto, RegistradaAt: formatTS(n.ts)})
	}
	// YYYY-MM-DD sorts chronologically as text.
	sort.Slice(out, func(i, j int) bool { return out[i].Semana > out[j].Semana })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// paramLimit is params.limit (a JSON number, or text as it arrives over
// HTTP), at least 1.
func paramLimit(params projection.Params, def int) (int, error) {
	raw, ok := params["limit"]
	if !ok {
		return def, nil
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
