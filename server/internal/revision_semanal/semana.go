package revision_semanal

import (
	"fmt"
	"sort"
	"time"

	"cauce/server/internal/core/projection"
)

// A civil date (no time zone) is a time.Time at 00:00 UTC; only its
// year/month/day matter.
const layoutFecha = "2006-01-02"

func parseFecha(s string) (time.Time, error) {
	return time.Parse(layoutFecha, s)
}

func formatFecha(f time.Time) string { return f.Format(layoutFecha) }

// lunes is the Monday on or before the civil date f (SPEC 2.1).
func lunes(f time.Time) time.Time {
	back := (int(f.Weekday()) + 6) % 7 // Monday 0 … Sunday 6
	return f.AddDate(0, 0, -back)
}

// fechaLocal is the civil date of instant t in loc.
func fechaLocal(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// semana is one local week: [desde, hasta) between two local midnights.
type semana struct {
	lunes time.Time // civil date
	desde time.Time
	hasta time.Time
}

// ventana builds the week starting on the civil Monday l. hasta is the next
// Monday's local midnight, not desde + 168 h: a DST week lasts 167 or 169 h.
func ventana(l time.Time, loc *time.Location) semana {
	next := l.AddDate(0, 0, 7)
	return semana{
		lunes: l,
		desde: medianocheLocal(l, loc),
		hasta: medianocheLocal(next, loc),
	}
}

func (s semana) contiene(t time.Time) bool {
	return !t.Before(s.desde) && t.Before(s.hasta)
}

// anterior is the week before s.
func (s semana) anterior(loc *time.Location) semana {
	return ventana(s.lunes.AddDate(0, 0, -7), loc)
}

// lunesPedido is the Monday of params.semana (any day is normalised), or of
// the local date of now when it is absent or empty.
func lunesPedido(params projection.Params, now time.Time, loc *time.Location) (time.Time, error) {
	text, ok, err := params.String("semana")
	if err != nil {
		return time.Time{}, err
	}
	if !ok || text == "" {
		return lunes(fechaLocal(now, loc)), nil
	}
	f, err := parseFecha(text)
	if err != nil {
		return time.Time{}, fmt.Errorf("param %q must be a date YYYY-MM-DD: %w", "semana", err)
	}
	return lunes(f), nil
}

// location resolves params.tz (IANA), required.
func location(params projection.Params) (*time.Location, error) {
	tz, ok, err := params.String("tz")
	if err != nil {
		return nil, err
	}
	if !ok || tz == "" {
		return nil, fmt.Errorf("missing required param %q", "tz")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("param %q: %w", "tz", err)
	}
	return loc, nil
}

// medianocheLocal is 00:00 local on civil date f with the RFC 5545 rule: a
// nonexistent local time uses the offset in effect before the gap, an
// ambiguous one its first occurrence. Same rule as alarmas and
// calendario_google; repeated here because features do not import each other.
func medianocheLocal(f time.Time, loc *time.Location) time.Time {
	y, m, d := f.Date()
	u := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	preGap := offsetAt(time.Date(y, m, d-1, 23, 0, 0, 0, loc))
	offs := []int{preGap}
	for _, p := range []time.Time{
		time.Date(y, m, d, 0, 0, 0, 0, loc),
		time.Date(y, m, d, 12, 0, 0, 0, loc),
		time.Date(y, m, d+1, 0, 0, 0, 0, loc),
	} {
		if off := offsetAt(p); !containsInt(offs, off) {
			offs = append(offs, off)
		}
	}
	var occs []time.Time
	for _, off := range offs {
		cand := u.Add(-time.Duration(off) * time.Second)
		local := cand.In(loc)
		yy, mm, dd := local.Date()
		hh, mi, _ := local.Clock()
		if yy == y && mm == m && dd == d && hh == 0 && mi == 0 {
			occs = append(occs, cand)
		}
	}
	if len(occs) > 0 {
		sort.Slice(occs, func(i, j int) bool { return occs[i].Before(occs[j]) })
		return occs[0]
	}
	return u.Add(-time.Duration(preGap) * time.Second)
}

func offsetAt(t time.Time) int {
	_, off := t.Zone()
	return off
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
