package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/google/uuid"
)

func serverCommands() []*command {
	return []*command{{
		Domain: "server", Verb: "health", Kind: "read",
		Short:       "Is the server up, and does the API token work?",
		Description: "Checks that the server answers GET /healthz and that the API token is accepted by reading one projection. Use it first when any other command fails with NETWORK_ERROR or PERMISSION_DENIED. It changes nothing. Returns base_url, healthz and auth; fails with NETWORK_ERROR (retryable) or PERMISSION_DENIED.",
		Flags:       []flagSpec{tzFlag()},
		Run:         runServerHealth,
	}, {
		Domain: "server", Verb: "devices", Kind: "read",
		Short:        "When each device last synced, and whether the phone is up to date (D22).",
		Description:  "Reads GET /sync/devices: for every device that synced (phone, web, cli), when it last pushed and pulled and up to which server_seq it has pulled. Use it after a write whose phone_received was false, to see whether the phone has it now: a write with server_seq S reached the phone once a phone device has pulled_through_seq >= S. It changes nothing. Returns now, server_seq, phone_up_to_date and devices with device_id, kind, last_push_at, last_pull_at, pulled_through_seq and up_to_date.",
		DataRequired: []string{"now", "server_seq", "phone_up_to_date", "devices"},
		Run:          runServerDevices,
	}}
}

func runServerDevices(c *cmdCtx) (*success, error) {
	cl, err := c.client()
	if err != nil {
		return nil, err
	}
	res, err := cl.devices(c.ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]map[string]any, 0, len(res.Devices))
	phones := 0
	for _, d := range res.Devices {
		kind := d.DeviceID
		if isPhone(d.DeviceID) {
			kind = "phone"
			phones++
		}
		devices = append(devices, map[string]any{
			"device_id":          d.DeviceID,
			"kind":               kind,
			"last_push_at":       d.LastPushAt,
			"last_pull_at":       d.LastPullAt,
			"pulled_through_seq": d.PulledThroughSeq,
			"up_to_date":         d.PulledThroughSeq != nil && *d.PulledThroughSeq >= res.ServerSeq,
		})
	}
	upToDate := res.phoneHas(res.ServerSeq)
	var warnings []string
	summary := fmt.Sprintf("%d device(s); the phone has everything up to server_seq %d.", len(devices), res.ServerSeq)
	switch {
	case phones == 0:
		upToDate = false
		summary = fmt.Sprintf("%d device(s); no phone has synced with device_id yet.", len(devices))
		warnings = append(warnings, "No phone has reported a pull yet; an older app pulls without device_id and is not tracked.")
	case !upToDate:
		summary = fmt.Sprintf("%d device(s); the phone is behind server_seq %d.", len(devices), res.ServerSeq)
	}
	return &success{
		Summary:  summary,
		Data:     map[string]any{"now": res.Now, "server_seq": res.ServerSeq, "phone_up_to_date": upToDate, "devices": devices},
		Warnings: warnings,
	}, nil
}

func runServerHealth(c *cmdCtx) (*success, error) {
	cfg, err := c.config()
	if err != nil {
		return nil, err
	}
	cl, err := c.client()
	if err != nil {
		return nil, err
	}
	c.input["base_url"] = cfg.BaseURL
	if err := cl.healthz(c.ctx); err != nil {
		return nil, err
	}
	if _, err := c.fetchActivas(); err != nil {
		return nil, err
	}
	return &success{
		Summary: "Server is up and the API token is accepted.",
		Data:    map[string]any{"base_url": cfg.BaseURL, "healthz": "ok", "auth": "ok", "user_id": cfg.UserID},
	}, nil
}

func readCommands() []*command {
	return []*command{
		{
			Domain: "adherencia", Verb: "list", Kind: "read",
			Short:       "Per remedio: expected, given and ignored doses (P2).",
			Description: "Lists, for every remedio alarm (deactivated ones included), the doses expected so far, the doses given and the ones ignored (projection adherencia_tratamiento). Use it to answer how a treatment is going or how many doses someone missed. --destinatario filters by exact name on the client. Returns items with alarma_id, destinatario, remedio, dosis_esperadas, dosis_dadas, ignoradas and ultima_dosis.",
			Flags: []flagSpec{tzFlag(),
				{Name: "destinatario", Kind: kindString, Desc: "Only rows of this destinatario (exact match)."},
				limitFlag()},
			Run: runAdherenciaList,
		},
		{
			Domain: "dosis", Verb: "history", Kind: "read",
			Short:       "Doses given, newest first (P3).",
			Description: "Lists the doses given, newest first, one per scheduled fire (projection historial_dosis). Use it to see when a medicine was last given. --destinatario filters on the server. Returns items with ts, destinatario and remedio.",
			Flags: []flagSpec{
				{Name: "destinatario", Kind: kindString, Desc: "Only doses of this destinatario."},
				limitFlag()},
			Run: runDosisHistory,
		},
		{
			Domain: "alarmas", Verb: "historial", Kind: "read",
			Short:       "What happened each time an alarm rang, newest first (P4).",
			Description: "Lists every alarm occurrence that rang, newest first (projection historial_disparos): when it rang, what was done (hecho, pospuesta, ignorada, or null while still unanswered), how many seconds it took and how many times it was snoozed. Use it to answer whether an alarm was attended or ignored and how fast. Default window: the last 7 days; --desde YYYY-MM-DD starts at local midnight of that day (config tz). Returns items with alarma_id, titulo, programada_para, disparada_at, resultado, atendida_at, segundos and veces_pospuesta.",
			Flags: []flagSpec{
				{Name: "alarma-id", Kind: kindString, Desc: "Only occurrences of this alarma_id (gcal: ids included)."},
				{Name: "desde", Kind: kindString, Pattern: `^[0-9]{4}-[0-9]{2}-[0-9]{2}$`, Desc: "First local day to include, YYYY-MM-DD (default: the last 7 days)."},
				tzFlag(), limitFlag()},
			DataRequired: []string{"items", "count", "has_more"},
			Run:          runAlarmasHistorial,
		},
	}
}

// disparoRow is one row of alarmas.historial_disparos (P4).
type disparoRow struct {
	AlarmaID       string  `json:"alarma_id"`
	Titulo         *string `json:"titulo"`
	ProgramadaPara string  `json:"programada_para"`
	DisparadaAt    string  `json:"disparada_at"`
	Resultado      *string `json:"resultado"`
	AtendidaAt     *string `json:"atendida_at"`
	Segundos       *int    `json:"segundos"`
	VecesPospuesta int     `json:"veces_pospuesta"`
}

func runAlarmasHistorial(c *cmdCtx) (*success, error) {
	limit := limitOf(c)
	_, loc, cerr := c.tz()
	if cerr != nil {
		return nil, cerr
	}
	params := url.Values{"limit": {strconv.Itoa(limit + 1)}}
	if c.flags.has("alarma-id") {
		params.Set("alarma_id", strings.TrimSpace(c.flags.str("alarma-id")))
	}
	if c.flags.has("desde") {
		day := strings.TrimSpace(c.flags.str("desde"))
		if !isDate(day) {
			return nil, (&cliError{Code: CodeInvalidArgument, Message: "--desde must be a date YYYY-MM-DD", Field: "desde", Received: day}).
				fix("cauce-cli alarmas historial --schema")
		}
		d, _ := time.Parse("2006-01-02", day)
		desde := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
		params.Set("desde", desde)
		c.input["desde_utc"] = desde
	}
	cl, cerr := c.client()
	if cerr != nil {
		return nil, cerr
	}
	var rows []disparoRow
	if err := cl.projection(c.ctx, "alarmas", "historial_disparos", params, &rows); err != nil {
		return nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	if rows == nil {
		rows = []disparoRow{}
	}
	counts := map[string]int{"hecho": 0, "pospuesta": 0, "ignorada": 0, "sin_respuesta": 0}
	for _, r := range rows {
		if r.Resultado == nil {
			counts["sin_respuesta"]++
		} else {
			counts[*r.Resultado]++
		}
	}
	var warnings []string
	if hasMore {
		warnings = append(warnings, fmt.Sprintf("Showing the newest %d; raise --limit or narrow --desde for more.", limit))
	}
	return &success{
		Summary: fmt.Sprintf("%d occurrence(s) rang: %d hecho, %d pospuesta, %d ignorada, %d unanswered.",
			len(rows), counts["hecho"], counts["pospuesta"], counts["ignorada"], counts["sin_respuesta"]),
		Data:     map[string]any{"items": rows, "count": len(rows), "has_more": hasMore, "totals": counts},
		Warnings: warnings,
		Human:    historialLines(rows, loc),
	}, nil
}

// historialLines is the human rendering of alarmas historial, one line per
// occurrence: local scheduled time, title, result and seconds, e.g.
// "27/11 08:15  despertar  ignorada  120 s".
func historialLines(rows []disparoRow, loc *time.Location) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	for _, r := range rows {
		titulo := r.AlarmaID
		if r.Titulo != nil && strings.TrimSpace(*r.Titulo) != "" {
			titulo = oneLine(*r.Titulo)
		}
		resultado := "sin respuesta"
		if r.Resultado != nil {
			resultado = *r.Resultado
		}
		segundos := "-"
		if r.Segundos != nil {
			segundos = fmt.Sprintf("%d s", *r.Segundos)
		}
		extra := ""
		if r.VecesPospuesta > 0 {
			extra = fmt.Sprintf("\tpospuesta %d", r.VecesPospuesta)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s%s\n", localStamp(r.ProgramadaPara, loc), titulo, resultado, segundos, extra)
	}
	_ = tw.Flush()
	return b.String()
}

func limitOf(c *cmdCtx) int {
	limit := 50
	if c.flags.has("limit") {
		limit = c.flags.int("limit")
	}
	c.input["limit"] = limit
	return limit
}

func page[T any](items []T, limit int) ([]T, map[string]any, []string) {
	total := len(items)
	shown := items
	if len(shown) > limit {
		shown = shown[:limit]
	}
	if shown == nil {
		shown = []T{}
	}
	data := map[string]any{"items": shown, "count": len(shown), "total": total, "has_more": total > len(shown)}
	var warnings []string
	if total > len(shown) {
		warnings = append(warnings, fmt.Sprintf("Showing %d of %d; raise --limit for more.", len(shown), total))
	}
	return shown, data, warnings
}

func runAdherenciaList(c *cmdCtx) (*success, error) {
	limit := limitOf(c)
	rows, err := c.fetchAdherencia()
	if err != nil {
		return nil, err
	}
	if c.flags.has("destinatario") {
		want := strings.TrimSpace(c.flags.str("destinatario"))
		var kept []adherenciaRow
		for _, r := range rows {
			if r.Destinatario == want {
				kept = append(kept, r)
			}
		}
		rows = kept
	}
	shown, data, warnings := page(rows, limit)
	esperadas, dadas, ignoradas := 0, 0, 0
	for _, r := range rows {
		esperadas += r.DosisEsperadas
		dadas += r.DosisDadas
		ignoradas += r.Ignoradas
	}
	data["totals"] = map[string]int{"dosis_esperadas": esperadas, "dosis_dadas": dadas, "ignoradas": ignoradas}
	_ = shown
	return &success{
		Summary:  fmt.Sprintf("%d remedio alarm(s): %d of %d expected doses given, %d ignored.", len(rows), dadas, esperadas, ignoradas),
		Data:     data,
		Warnings: warnings,
	}, nil
}

type dosisRow struct {
	TS           string `json:"ts"`
	Destinatario string `json:"destinatario"`
	Remedio      string `json:"remedio"`
}

func runDosisHistory(c *cmdCtx) (*success, error) {
	limit := limitOf(c)
	cl, err := c.client()
	if err != nil {
		return nil, err
	}
	params := url.Values{}
	if c.flags.has("destinatario") {
		params.Set("destinatario", strings.TrimSpace(c.flags.str("destinatario")))
	}
	var rows []dosisRow
	if err := cl.projection(c.ctx, "alarmas", "historial_dosis", params, &rows); err != nil {
		return nil, err
	}
	_, data, warnings := page(rows, limit)
	return &success{Summary: fmt.Sprintf("%d dose(s) given.", len(rows)), Data: data, Warnings: warnings}, nil
}

// reunionRow is one row of calendario_google.reuniones_proximas.
type reunionRow struct {
	ReunionID string          `json:"reunion_id"`
	SerieID   string          `json:"serie_id"`
	Cuenta    string          `json:"cuenta"`
	Titulo    string          `json:"titulo"`
	Inicio    string          `json:"inicio"`
	Fin       string          `json:"fin"`
	TodoElDia bool            `json:"todo_el_dia"`
	Aviso     json.RawMessage `json:"aviso"`
	AvisoEn   *string         `json:"aviso_en"`
	// CalendarioPropio and RecordatorioGoogleMin are optional in P1
	// (calendario_google v4); pointers so an older server's rows omit them.
	CalendarioPropio      *bool `json:"calendario_propio,omitempty"`
	RecordatorioGoogleMin *int  `json:"recordatorio_google_min"`
}

func reunionesCommands() []*command {
	return []*command{
		{
			Domain: "reuniones", Verb: "list", Kind: "read",
			Short:       "Upcoming Google meetings with their aviso (calendario_google P1).",
			Description: "Lists the upcoming Google Calendar meetings the phone synced, with the aviso in force and when it rings (projection reuniones_proximas). Use it to find the serie_id needed by reuniones aviso. Meetings are read-only: cauce never writes to Google. Returns items with reunion_id, serie_id, cuenta, titulo, inicio, fin, todo_el_dia, aviso, aviso_en, calendario_propio (false for a colleague's shared calendar) and recordatorio_google_min (the Google reminder, rung by the Google Calendar app, not by cauce; cauce cannot change it).",
			Flags:       []flagSpec{tzFlag(), limitFlag()},
			Run:         runReunionesList,
		},
		{
			Domain: "reuniones", Verb: "aviso", Kind: "write",
			Short:       "Set the aviso of a meeting series (aviso_reunion_editado v1).",
			Description: "Sets the aviso of a whole Google meeting series with aviso_reunion_editado v1: --minutos-antes N (0..40320) for timed meetings, --hora HH:MM for all-day meetings, or --apagado to silence it. The edit wins over the Google reminder for this and later occurrences. Use --dry-run to save a plan, then plan apply. Returns the planned or sent change.",
			Flags: []flagSpec{
				{Name: "serie-id", Kind: kindString, Required: true, Desc: "serie_id from reuniones list."},
				{Name: "minutos-antes", Kind: kindInt, Min: intp(0), Max: intp(maxMinutosAntes), Desc: "Minutes before the start (timed meetings)."},
				{Name: "hora", Kind: kindString, Pattern: `^[0-9]{1,2}:[0-5][0-9]$`, Desc: "Local time of the aviso (all-day meetings), HH:MM."},
				{Name: "apagado", Kind: kindBool, Desc: "Turn the aviso off for the series."},
				tzFlag(),
			},
			Constraints: map[string]any{"oneOf": []any{
				map[string]any{"required": []string{"minutos-antes"}, "not": map[string]any{"anyOf": []any{map[string]any{"required": []string{"hora"}}, map[string]any{"required": []string{"apagado"}}}}},
				map[string]any{"required": []string{"hora"}, "not": map[string]any{"anyOf": []any{map[string]any{"required": []string{"minutos-antes"}}, map[string]any{"required": []string{"apagado"}}}}},
				map[string]any{"required": []string{"apagado"}, "not": map[string]any{"anyOf": []any{map[string]any{"required": []string{"minutos-antes"}}, map[string]any{"required": []string{"hora"}}}}},
			}},
			Run: runReunionesAviso,
		},
	}
}

func (c *cmdCtx) fetchReuniones() ([]reunionRow, *cliError) {
	tz, _, err := c.tz()
	if err != nil {
		return nil, err
	}
	cl, err := c.client()
	if err != nil {
		return nil, err
	}
	var rows []reunionRow
	if err := cl.projection(c.ctx, "calendario_google", "reuniones_proximas", url.Values{"tz": {tz}}, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func runReunionesList(c *cmdCtx) (*success, error) {
	limit := limitOf(c)
	rows, err := c.fetchReuniones()
	if err != nil {
		return nil, err
	}
	_, loc, err := c.tz()
	if err != nil {
		return nil, err
	}
	shown, data, warnings := page(rows, limit)
	return &success{
		Summary:  fmt.Sprintf("%d upcoming meeting(s).", len(rows)),
		Data:     data,
		Warnings: warnings,
		Human:    reunionesTable(shown, loc),
	}, nil
}

// reunionesTable is the human rendering of reuniones list: "propio" says
// whether the meeting is on the account's own calendar and "google" is the
// Google reminder, which the Google Calendar app rings, not cauce.
func reunionesTable(rows []reunionRow, loc *time.Location) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "inicio\ttitulo\tcuenta\tpropio\tgoogle\tsuena")
	for _, r := range rows {
		inicio := localStamp(r.Inicio, loc)
		if r.TodoElDia && len(r.Inicio) >= 10 {
			inicio = r.Inicio[8:10] + "/" + r.Inicio[5:7] + " todo el día"
		}
		propio := "-"
		if r.CalendarioPropio != nil {
			propio = map[bool]string{true: "sí", false: "no"}[*r.CalendarioPropio]
		}
		google := "-"
		if r.RecordatorioGoogleMin != nil {
			google = fmt.Sprintf("%d min", *r.RecordatorioGoogleMin)
		}
		suena := "no suena"
		if r.AvisoEn != nil {
			suena = localStamp(*r.AvisoEn, loc)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", inicio, oneLine(r.Titulo), r.Cuenta, propio, google, suena)
	}
	_ = tw.Flush()
	if len(rows) == 0 {
		return "Ninguna alarma sonó en ese período.\n"
	}
	return b.String()
}

// localStamp renders an RFC 3339 instant as "dd/mm HH:MM" in loc.
func localStamp(value string, loc *time.Location) string {
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return value
	}
	return t.In(loc).Format("02/01 15:04")
}

// oneLine keeps user text on one table row.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func runReunionesAviso(c *cmdCtx) (*success, error) {
	serie := strings.TrimSpace(c.flags.str("serie-id"))
	n := 0
	for _, f := range []string{"minutos-antes", "hora", "apagado"} {
		if c.flags.has(f) && (f != "apagado" || c.flags.bool(f)) {
			n++
		}
	}
	if n != 1 {
		return nil, (&cliError{Code: CodeMissingRequiredFlag, Message: "pass exactly one of --minutos-antes, --hora or --apagado", Field: "minutos-antes", Allowed: []string{"minutos-antes", "hora", "apagado"}}).
			fix("cauce-cli reuniones aviso --schema")
	}
	payload := map[string]any{"serie_id": serie}
	mode := ""
	switch {
	case c.flags.has("minutos-antes"):
		payload["minutos_antes"] = c.flags.int("minutos-antes")
		mode = "minutos_antes"
	case c.flags.has("hora"):
		h, ok := normalizeHora(c.flags.str("hora"))
		if !ok {
			return nil, (&cliError{Code: CodeInvalidArgument, Message: "--hora must be HH:MM (24 h)", Field: "hora"})
		}
		payload["hora"] = h
		mode = "hora"
	default:
		payload["apagado"] = true
		mode = "apagado"
	}
	rows, err := c.fetchReuniones()
	if err != nil {
		return nil, err
	}
	var series []reunionRow
	for _, r := range rows {
		if r.SerieID == serie {
			series = append(series, r)
		}
	}
	if len(series) == 0 {
		return nil, (&cliError{Code: CodeNotFound, Message: "no upcoming meeting has this serie_id", Field: "serie-id"}).fix("cauce-cli reuniones list --json")
	}
	var warnings []string
	allDay := series[0].TodoElDia
	if mode == "minutos_antes" && allDay {
		warnings = append(warnings, "This is an all-day meeting: --hora is the usual aviso; minutos_antes counts from midnight UTC of its day.")
	}
	if mode == "hora" && !allDay {
		warnings = append(warnings, "This meeting has a start time: --minutos-antes is the usual aviso; --hora rings at that local time on its day.")
	}
	raw, _ := json.Marshal(payload)
	eid, _ := uuid.NewV7()
	p := &Plan{
		Command: "reuniones.aviso",
		Events:  []PlanEvent{{ID: eid.String(), Type: "aviso_reunion_editado", V: vAvisoReunion, Payload: raw}},
		Changes: []Change{{Kind: "modify", Event: "aviso_reunion_editado", SerieID: serie}},
	}
	var res *success
	var serr error
	if c.flags.bool("dry-run") {
		res, serr = c.dryRun(p, fmt.Sprintf("Would set the aviso (%s) of 1 meeting series (%d upcoming occurrence(s)).", mode, len(series)))
	} else {
		res, serr = c.send(p, fmt.Sprintf("Set the aviso (%s) of 1 meeting series.", mode))
		if serr == nil {
			next := []NextAction{{Command: "cauce-cli reuniones list --json", Reason: "Check the new aviso_en."}}
			for _, n := range res.Next {
				if strings.HasPrefix(n.Command, "cauce-cli server devices") {
					next = append(next, n)
				}
			}
			res.Next = next
		}
	}
	if serr != nil {
		return nil, serr
	}
	res.Warnings = append(warnings, res.Warnings...)
	return res, nil
}
