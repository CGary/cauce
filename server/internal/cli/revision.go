package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// revision_semanal commands (schema/features/revision_semanal/SPEC.md,
// section 5): read the weekly summary (P1) and the list of reviews (P2), and
// register the review of a week with revision_semanal_registrada v1.

const (
	vRevisionRegistrada = 1
	maxNotaChars        = 2000
	otherAlarmsShown    = 5
	notaPreviewChars    = 60
)

const semanaPattern = `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`

func revisionCommands() []*command {
	return []*command{
		{
			Domain: "revision", Verb: "semana", Kind: "read",
			Short:       "Weekly review: alarms attended or ignored, meetings, and the notes (revision_semanal P1).",
			Description: "Reads the summary of one week, Monday to Monday in local time (projection resumen_semana): alarm firings with hecho, ignoradas, sin_respuesta, pospuestas and the median seconds to answer, one row per alarm with atencion true when it was ignored at least twice and at least half the time, own-calendar meetings with minutes, overlaps and the per-day split, the same counters for the previous week, this week's note and the previous week's note. Use it to review how the week went before writing the intention for the next one. --semana takes any date and the server moves it to that week's Monday; without it the week is the one that contains now. Returns the projection as is in data.",
			Flags: []flagSpec{
				{Name: "semana", Kind: kindString, Pattern: semanaPattern, Desc: "Any date YYYY-MM-DD; its week (Monday to Monday) is shown. Default: the current week."},
				tzFlag(),
			},
			DataRequired: []string{"semana", "desde", "hasta", "en_curso", "alarmas", "reuniones", "anterior", "nota", "nota_anterior"},
			Run:          runRevisionSemana,
		},
		{
			Domain: "revision", Verb: "lista", Kind: "read",
			Short:       "Weeks that already have a registered review, newest first (revision_semanal P2).",
			Description: "Lists the weeks whose review was registered, newest first, with the note and when it was registered (projection revisiones). Use it to find which weeks were reviewed and to reread past intentions. The server returns the 12 most recent unless --limit is given. Returns items with semana, nota and registrada_at, and count.",
			Flags: []flagSpec{
				tzFlag(),
				{Name: "limit", Kind: kindInt, Min: intp(1), Max: intp(500), Desc: "Maximum weeks to return (server default 12)."},
			},
			DataRequired: []string{"items", "count"},
			Run:          runRevisionLista,
		},
		{
			Domain: "revision", Verb: "registrar", Kind: "write",
			Short:       "Register the review of a week with a note (revision_semanal_registrada v1).",
			Description: "Registers the weekly review with revision_semanal_registrada v1 and device_id cli: --semana is any date and the event carries that week's Monday; --nota is the intention for the next week (0 to 2000 characters; an empty --nota means reviewed without writing one). Registering the same week again replaces the earlier note, and a warning says so with the text being replaced. Use --dry-run to save a plan and review it, then plan apply; --apply sends at once. Returns the planned or sent change.",
			Flags: []flagSpec{
				{Name: "semana", Kind: kindString, Required: true, Pattern: semanaPattern, Desc: "Any date YYYY-MM-DD of the week reviewed; the event carries its Monday."},
				{Name: "nota", Kind: kindString, Required: true, Desc: "Intention for the next week, at most 2000 characters; \"\" means reviewed without an intention."},
				tzFlag(),
			},
			Run: runRevisionRegistrar,
		},
	}
}

// ---- P1 / P2 shapes ----

type revAlarma struct {
	AlarmaID  string   `json:"alarma_id"`
	Titulo    *string  `json:"titulo"`
	Tipo      *string  `json:"tipo"`
	Disparos  int      `json:"disparos"`
	Hecho     int      `json:"hecho"`
	Ignoradas int      `json:"ignoradas"`
	Mediana   *float64 `json:"mediana_segundos"`
	Atencion  bool     `json:"atencion"`
}

type revDia struct {
	Fecha    string `json:"fecha"`
	Cantidad int    `json:"cantidad"`
	Minutos  int    `json:"minutos"`
}

type revNota struct {
	Semana       string `json:"semana"`
	Texto        string `json:"texto"`
	RegistradaAt string `json:"registrada_at"`
}

type revResumen struct {
	Semana  string `json:"semana"`
	EnCurso bool   `json:"en_curso"`
	Alarmas struct {
		Disparos     int         `json:"disparos"`
		Hecho        int         `json:"hecho"`
		Ignoradas    int         `json:"ignoradas"`
		SinRespuesta int         `json:"sin_respuesta"`
		Pospuestas   int         `json:"pospuestas"`
		Mediana      *float64    `json:"mediana_segundos"`
		PorAlarma    []revAlarma `json:"por_alarma"`
	} `json:"alarmas"`
	Reuniones struct {
		Cantidad int      `json:"cantidad"`
		Minutos  int      `json:"minutos"`
		Solapes  int      `json:"solapes"`
		PorDia   []revDia `json:"por_dia"`
	} `json:"reuniones"`
	Anterior struct {
		Disparos          int `json:"disparos"`
		Ignoradas         int `json:"ignoradas"`
		ReunionesCantidad int `json:"reuniones_cantidad"`
		ReunionesMinutos  int `json:"reuniones_minutos"`
	} `json:"anterior"`
	Nota         *revNota `json:"nota"`
	NotaAnterior *revNota `json:"nota_anterior"`
}

type revFila struct {
	Semana       string `json:"semana"`
	Nota         string `json:"nota"`
	RegistradaAt string `json:"registrada_at"`
}

// ---- pure helpers ----

// lunesDe returns the Monday (YYYY-MM-DD) of the week of any valid date.
func lunesDe(date string) (string, bool) {
	if !isDate(date) {
		return "", false
	}
	d, _ := time.Parse("2006-01-02", date)
	back := (int(d.Weekday()) + 6) % 7
	return d.AddDate(0, 0, -back).Format("2006-01-02"), true
}

func addDays(date string, n int) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return d.AddDate(0, 0, n).Format("2006-01-02")
}

// shortDate renders YYYY-MM-DD as dd/mm.
func shortDate(date string) string {
	if len(date) != 10 {
		return date
	}
	return date[8:10] + "/" + date[5:7]
}

var diasES = []string{"dom", "lun", "mar", "mié", "jue", "vie", "sáb"}

func diaCorto(date string) string {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return diasES[d.Weekday()]
}

// fmtDelta renders "(antes 10, +2)" comparing a week with the previous one.
func fmtDelta(cur, prev int) string {
	switch {
	case cur > prev:
		return fmt.Sprintf("(antes %d, +%d)", prev, cur-prev)
	case cur < prev:
		return fmt.Sprintf("(antes %d, -%d)", prev, prev-cur)
	}
	return fmt.Sprintf("(antes %d, igual)", prev)
}

// fmtDeltaMin is fmtDelta for minutes: "(antes 30 min, +1 h 30 min)".
func fmtDeltaMin(cur, prev int) string {
	switch {
	case cur > prev:
		return fmt.Sprintf("(antes %s, +%s)", fmtMinutos(prev), fmtMinutos(cur-prev))
	case cur < prev:
		return fmt.Sprintf("(antes %s, -%s)", fmtMinutos(prev), fmtMinutos(prev-cur))
	}
	return fmt.Sprintf("(antes %s, igual)", fmtMinutos(prev))
}

// fmtMinutos renders minutes as "3 h 30 min", "2 h" or "45 min".
func fmtMinutos(m int) string {
	switch {
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

func fmtSegundos(v *float64) string {
	if v == nil {
		return "-"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64) + " s"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func alarmaName(a revAlarma) string {
	if a.Titulo != nil && strings.TrimSpace(*a.Titulo) != "" {
		return oneLine(*a.Titulo)
	}
	return a.AlarmaID
}

// ---- revision semana ----

func runRevisionSemana(c *cmdCtx) (*success, error) {
	tz, _, cerr := c.tz()
	if cerr != nil {
		return nil, cerr
	}
	params := url.Values{"tz": {tz}}
	if c.flags.has("semana") {
		day := strings.TrimSpace(c.flags.str("semana"))
		if !isDate(day) {
			return nil, (&cliError{Code: CodeInvalidArgument, Message: "--semana must be a date YYYY-MM-DD", Field: "semana", Received: day}).
				fix("cauce-cli revision semana --schema")
		}
		params.Set("semana", day)
	}
	var raw json.RawMessage
	cl, cerr := c.client()
	if cerr != nil {
		return nil, cerr
	}
	if err := cl.projection(c.ctx, "revision_semanal", "resumen_semana", params, &raw); err != nil {
		return nil, err
	}
	var r revResumen
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, errorf(CodeInternal, "projection revision_semanal.resumen_semana returned an unexpected body")
	}
	var next []NextAction
	if r.Nota == nil {
		next = append(next, NextAction{
			Command: fmt.Sprintf("cauce-cli revision registrar --semana %s --nota \"<intention>\" --dry-run --json", r.Semana),
			Reason:  "This week has no note yet: write the intention for the next one.",
		})
	}
	return &success{
		Summary: fmt.Sprintf("Week %s: %d alarm firing(s), %d ignored; %d meeting(s).", r.Semana, r.Alarmas.Disparos, r.Alarmas.Ignoradas, r.Reuniones.Cantidad),
		Data:    raw,
		Next:    next,
		Human:   resumenHuman(r),
	}, nil
}

// resumenHuman is the short Spanish rendering of revision semana.
func resumenHuman(r revResumen) string {
	var b strings.Builder
	estado := "cerrada"
	if r.EnCurso {
		estado = "en curso"
	}
	fmt.Fprintf(&b, "Semana del %s al %s (%s)\n", shortDate(r.Semana), shortDate(addDays(r.Semana, 6)), estado)
	a := r.Alarmas
	fmt.Fprintf(&b, "Alarmas: %s %s; %s, %s %s, %d sin respuesta, %d pospuestas; mediana %s\n",
		plural(a.Disparos, "disparo", "disparos"), fmtDelta(a.Disparos, r.Anterior.Disparos),
		plural(a.Hecho, "hecha", "hechas"), plural(a.Ignoradas, "ignorada", "ignoradas"), fmtDelta(a.Ignoradas, r.Anterior.Ignoradas),
		a.SinRespuesta, a.Pospuestas, fmtSegundos(a.Mediana))
	b.WriteString(alarmasHuman(a.PorAlarma))
	m := r.Reuniones
	fmt.Fprintf(&b, "Reuniones: %s %s, %s %s, %s\n",
		plural(m.Cantidad, "reunión", "reuniones"), fmtDelta(m.Cantidad, r.Anterior.ReunionesCantidad),
		fmtMinutos(m.Minutos), fmtDeltaMin(m.Minutos, r.Anterior.ReunionesMinutos),
		plural(m.Solapes, "solape", "solapes"))
	for _, d := range m.PorDia {
		if d.Cantidad > 0 {
			fmt.Fprintf(&b, "  %s %s: %s, %s\n", diaCorto(d.Fecha), shortDate(d.Fecha), plural(d.Cantidad, "reunión", "reuniones"), fmtMinutos(d.Minutos))
		}
	}
	if r.NotaAnterior != nil {
		fmt.Fprintf(&b, "Intención de la semana anterior (%s):\n%s", shortDate(r.NotaAnterior.Semana), notaHuman(r.NotaAnterior.Texto))
	} else {
		b.WriteString("Intención de la semana anterior: no se registró.\n")
	}
	if r.Nota != nil {
		fmt.Fprintf(&b, "Intención de esta semana:\n%s", notaHuman(r.Nota.Texto))
	} else {
		b.WriteString("Intención de esta semana: sin registrar.\n")
	}
	return b.String()
}

// alarmasHuman lists the alarms that ask for attention first and then up to
// otherAlarmsShown more; the server order already puts atencion first.
func alarmasHuman(rows []revAlarma) string {
	var b strings.Builder
	others := 0
	for _, a := range rows {
		if !a.Atencion {
			others++
			if others > otherAlarmsShown {
				continue
			}
		}
		mark := "  "
		if a.Atencion {
			mark = "! "
		}
		fmt.Fprintf(&b, "%s%s: %d de %d ignoradas, %s, mediana %s\n", mark, alarmaName(a), a.Ignoradas, a.Disparos, plural(a.Hecho, "hecha", "hechas"), fmtSegundos(a.Mediana))
	}
	if others > otherAlarmsShown {
		fmt.Fprintf(&b, "  ... y %d alarmas más (--json)\n", others-otherAlarmsShown)
	}
	return b.String()
}

func notaHuman(text string) string {
	if strings.TrimSpace(text) == "" {
		return "  (revisada, sin intención escrita)\n"
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	return "  " + strings.Join(lines, "\n  ") + "\n"
}

// ---- revision lista ----

func runRevisionLista(c *cmdCtx) (*success, error) {
	_, loc, cerr := c.tz()
	if cerr != nil {
		return nil, cerr
	}
	params := url.Values{}
	if c.flags.has("limit") {
		params.Set("limit", strconv.Itoa(c.flags.int("limit")))
	}
	cl, cerr := c.client()
	if cerr != nil {
		return nil, cerr
	}
	var rows []revFila
	if err := cl.projection(c.ctx, "revision_semanal", "revisiones", params, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		rows = []revFila{}
	}
	return &success{
		Summary: fmt.Sprintf("%d reviewed week(s).", len(rows)),
		Data:    map[string]any{"items": rows, "count": len(rows)},
		Human:   revisionesTable(rows, loc),
	}, nil
}

func revisionesTable(rows []revFila, loc *time.Location) string {
	if len(rows) == 0 {
		return "Todavía no hay semanas revisadas.\n"
	}
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "semana\tregistrada\tintención")
	for _, r := range rows {
		nota := "(sin intención)"
		if strings.TrimSpace(r.Nota) != "" {
			nota = truncRunes(oneLine(r.Nota), notaPreviewChars)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", r.Semana, localStamp(r.RegistradaAt, loc), nota)
	}
	_ = tw.Flush()
	return b.String()
}

// ---- revision registrar ----

// validateNota enforces the 2000-character limit (code points, like the
// JSON Schema maxLength).
func validateNota(nota string) *cliError {
	if n := utf8.RuneCountInString(nota); n > maxNotaChars {
		return (&cliError{Code: CodeInvalidArgument, Message: fmt.Sprintf("--nota has %d characters; the limit is %d", n, maxNotaChars), Field: "nota", Received: n}).
			fix("cauce-cli revision registrar --schema")
	}
	return nil
}

func runRevisionRegistrar(c *cmdCtx) (*success, error) {
	day := strings.TrimSpace(c.flags.str("semana"))
	lunes, ok := lunesDe(day)
	if !ok {
		return nil, (&cliError{Code: CodeInvalidArgument, Message: "--semana must be a date YYYY-MM-DD", Field: "semana", Received: day}).
			fix("cauce-cli revision registrar --schema")
	}
	nota := c.flags.str("nota")
	if err := validateNota(nota); err != nil {
		return nil, err
	}
	c.input["semana_lunes"] = lunes
	previous, err := c.fetchNota(lunes)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(map[string]any{"semana": lunes, "nota": nota})
	eid, _ := uuid.NewV7()
	kind := "create"
	var warnings []string
	if previous != nil {
		kind = "modify"
		warnings = append(warnings, replaceWarning(lunes, previous))
	}
	p := &Plan{
		Command: "revision.registrar",
		Events:  []PlanEvent{{ID: eid.String(), Type: "revision_semanal_registrada", V: vRevisionRegistrada, Payload: raw}},
		Changes: []Change{{Kind: kind, Event: "revision_semanal_registrada", Semana: lunes}},
	}
	var res *success
	var serr error
	if c.flags.bool("dry-run") {
		res, serr = c.dryRun(p, fmt.Sprintf("Would register the review of the week of %s (%d character note).", lunes, utf8.RuneCountInString(nota)))
	} else {
		res, serr = c.send(p, fmt.Sprintf("Registered the review of the week of %s.", lunes))
		if serr == nil {
			res.Next = revisionNext(lunes, res.Next)
		}
	}
	if serr != nil {
		return nil, serr
	}
	res.Warnings = append(warnings, res.Warnings...)
	return res, nil
}

func replaceWarning(lunes string, previous *revNota) string {
	text := "(empty: reviewed without an intention)"
	if strings.TrimSpace(previous.Texto) != "" {
		text = fmt.Sprintf("%q", truncRunes(oneLine(previous.Texto), 120))
	}
	return fmt.Sprintf("The week of %s already has a note, registered at %s; this replaces it. Current text: %s.", lunes, previous.RegistradaAt, text)
}

// revisionNext keeps the server-devices hint of send and points to the week.
func revisionNext(lunes string, sent []NextAction) []NextAction {
	next := []NextAction{{Command: "cauce-cli revision semana --semana " + lunes + " --json", Reason: "Check the week as the server now projects it."}}
	for _, n := range sent {
		if strings.HasPrefix(n.Command, "cauce-cli server devices") {
			next = append(next, n)
		}
	}
	return next
}

// fetchNota returns the note currently in force for a week (nil if none).
func (c *cmdCtx) fetchNota(lunes string) (*revNota, *cliError) {
	tz, _, err := c.tz()
	if err != nil {
		return nil, err
	}
	cl, err := c.client()
	if err != nil {
		return nil, err
	}
	var r revResumen
	params := url.Values{"tz": {tz}, "semana": {lunes}}
	if err := cl.projection(c.ctx, "revision_semanal", "resumen_semana", params, &r); err != nil {
		return nil, err
	}
	return r.Nota, nil
}
