package revision_semanal_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cauce/server/internal/auth"
	"cauce/server/internal/core/event"
	"cauce/server/internal/core/projection"
	"cauce/server/internal/core/store"
	"cauce/server/internal/projections"
	"cauce/server/internal/revision_semanal"
	syncapi "cauce/server/internal/sync"
)

// Invented test token; never a real one.
const testToken = "test-token-0000000000000000000000000000"

// newServer is the real HTTP stack in-process, wired like cmd/cauce: auth
// middleware, sync.Pusher with schema validation, the projections handler and
// a temp SQLite store.
func newServer(t *testing.T, now time.Time) *httptest.Server {
	t.Helper()
	t.Setenv("CAUCE_USER_ID", "u1")
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "cauce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	validator, err := event.NewValidator()
	if err != nil {
		t.Fatal(err)
	}
	registry := projection.NewRegistry()
	registry.MustRegister(revision_semanal.Projections()...)
	clock := func() time.Time { return now }
	mux := http.NewServeMux()
	mux.Handle("POST /sync/push", (&syncapi.Pusher{Store: st, Validator: validator, Now: clock}).PushHandler())
	mux.Handle("GET /api/projections/{feature}/{name}", &projections.Handler{Store: st, Registry: registry, Now: clock})
	srv := httptest.NewServer(auth.Require(auth.Config{Enabled: true, Token: testToken}, mux))
	t.Cleanup(srv.Close)
	return srv
}

func do(t *testing.T, srv *httptest.Server, method, path, body string) (int, []byte) {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, srv.URL+path, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, out
}

func pushNota(t *testing.T, srv *httptest.Server, id, ts, payload string) (int, string) {
	t.Helper()
	body := fmt.Sprintf(`{"events":[{"id":%q,"user_id":"u1","device_id":"web","type":"revision_semanal_registrada","v":1,"ts":%q,"payload":%s}]}`,
		id, ts, payload)
	code, out := do(t, srv, http.MethodPost, "/sync/push", body)
	return code, string(out)
}

func TestPushAndReadThroughHTTP(t *testing.T) {
	srv := newServer(t, time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC))

	if code, out := pushNota(t, srv, "0190d000-0000-7000-8000-000000000001", "2026-11-22T22:00:00Z",
		`{"semana":"2026-11-16","nota":"Responder a la primera"}`); code != http.StatusOK {
		t.Fatalf("push previous week: %d %s", code, out)
	}
	if code, out := pushNota(t, srv, "0190d000-0000-7000-8000-000000000002", "2026-11-28T14:00:00Z",
		`{"semana":"2026-11-23","nota":"Primera"}`); code != http.StatusOK {
		t.Fatalf("push: %d %s", code, out)
	}
	// Re-registering the same week replaces it (newest ts wins).
	if code, out := pushNota(t, srv, "0190d000-0000-7000-8000-000000000003", "2026-11-28T14:30:00Z",
		`{"semana":"2026-11-23","nota":"Corregida"}`); code != http.StatusOK {
		t.Fatalf("push again: %d %s", code, out)
	}

	// No `now` in the query: the endpoint injects the server clock; `semana`
	// is a Thursday and is normalised to its Monday.
	code, out := do(t, srv, http.MethodGet, "/api/projections/revision_semanal/resumen_semana?tz=America/La_Paz&semana=2026-11-26", "")
	if code != http.StatusOK {
		t.Fatalf("resumen_semana: %d %s", code, out)
	}
	var resumen struct {
		Semana  string `json:"semana"`
		Desde   string `json:"desde"`
		Hasta   string `json:"hasta"`
		EnCurso bool   `json:"en_curso"`
		Nota    *struct {
			Texto        string `json:"texto"`
			RegistradaAt string `json:"registrada_at"`
		} `json:"nota"`
		NotaAnterior *struct {
			Semana string `json:"semana"`
			Texto  string `json:"texto"`
		} `json:"nota_anterior"`
		Reuniones struct {
			PorDia []json.RawMessage `json:"por_dia"`
		} `json:"reuniones"`
	}
	if err := json.Unmarshal(out, &resumen); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if resumen.Semana != "2026-11-23" || resumen.Desde != "2026-11-23T04:00:00Z" ||
		resumen.Hasta != "2026-11-30T04:00:00Z" || !resumen.EnCurso {
		t.Fatalf("week = %+v", resumen)
	}
	if resumen.Nota == nil || resumen.Nota.Texto != "Corregida" || resumen.Nota.RegistradaAt != "2026-11-28T14:30:00Z" {
		t.Fatalf("nota = %+v", resumen.Nota)
	}
	if resumen.NotaAnterior == nil || resumen.NotaAnterior.Semana != "2026-11-16" || resumen.NotaAnterior.Texto != "Responder a la primera" {
		t.Fatalf("nota_anterior = %+v", resumen.NotaAnterior)
	}
	if len(resumen.Reuniones.PorDia) != 7 {
		t.Fatalf("por_dia has %d rows", len(resumen.Reuniones.PorDia))
	}

	// P2: limit arrives as text over HTTP.
	code, out = do(t, srv, http.MethodGet, "/api/projections/revision_semanal/revisiones?limit=1", "")
	if code != http.StatusOK {
		t.Fatalf("revisiones: %d %s", code, out)
	}
	var lista []struct {
		Semana string `json:"semana"`
		Nota   string `json:"nota"`
	}
	if err := json.Unmarshal(out, &lista); err != nil {
		t.Fatal(err)
	}
	if len(lista) != 1 || lista[0].Semana != "2026-11-23" || lista[0].Nota != "Corregida" {
		t.Fatalf("revisiones = %+v", lista)
	}
}

func TestInvalidEventIsRejected(t *testing.T) {
	srv := newServer(t, time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC))
	tests := []struct{ name, payload string }{
		{"nota too long", fmt.Sprintf(`{"semana":"2026-11-23","nota":%q}`, strings.Repeat("a", 2001))},
		{"missing nota", `{"semana":"2026-11-23"}`},
		{"missing semana", `{"nota":"x"}`},
		{"semana not YYYY-MM-DD", `{"semana":"2026-11-3","nota":"x"}`},
		{"nota not a string", `{"semana":"2026-11-23","nota":5}`},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id := fmt.Sprintf("0190d000-0000-7000-8000-0000000001%02d", i)
			if code, out := pushNota(t, srv, id, "2026-11-28T14:00:00Z", tc.payload); code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", code, out)
			}
		})
	}
	// 2000 characters (not bytes) is the limit: accented text still fits.
	if code, out := pushNota(t, srv, "0190d000-0000-7000-8000-000000000200", "2026-11-28T14:00:00Z",
		fmt.Sprintf(`{"semana":"2026-11-23","nota":%q}`, strings.Repeat("ñ", 2000))); code != http.StatusOK {
		t.Fatalf("2000 characters must be accepted: %d %s", code, out)
	}
	// Nothing invalid reached the log.
	code, out := do(t, srv, http.MethodGet, "/api/projections/revision_semanal/revisiones", "")
	if code != http.StatusOK {
		t.Fatalf("revisiones: %d %s", code, out)
	}
	var lista []json.RawMessage
	if err := json.Unmarshal(out, &lista); err != nil || len(lista) != 1 {
		t.Fatalf("want exactly the one valid review, got %s", out)
	}
}

func TestBadParamsAreBadRequest(t *testing.T) {
	srv := newServer(t, time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC))
	for _, path := range []string{
		"/api/projections/revision_semanal/resumen_semana",                         // tz missing
		"/api/projections/revision_semanal/resumen_semana?tz=Mars/Olympus",         // unknown tz
		"/api/projections/revision_semanal/resumen_semana?tz=UTC&semana=noviembre", // not a date
		"/api/projections/revision_semanal/revisiones?limit=0",
	} {
		if code, out := do(t, srv, http.MethodGet, path, ""); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400: %s", path, code, out)
		}
	}
}
