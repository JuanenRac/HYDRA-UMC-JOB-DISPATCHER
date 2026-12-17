// HYDRA-UMC-JOB-DISPATCHER - src/api/api_reload_hold_gaps_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/sqlitestore"
)

func do(s *Server, method, path, remote string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	if remote != "" {
		req.RemoteAddr = remote
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

func TestReloadConfig_IsAbsentWithoutAReloader(t *testing.T) {
	s := New(dispatcher.NewEngine())
	if rec := do(s, http.MethodPost, "/admin/reload-config", "127.0.0.1:5000"); rec.Code != http.StatusNotFound {
		t.Fatalf("no reloader = %d, want 404", rec.Code)
	}
}

func TestReloadConfig_OnlyPostFromThisMachine(t *testing.T) {
	s := New(dispatcher.NewEngine())
	calls := 0
	s.SetConfigReloader(func() (map[string]any, error) {
		calls++
		return map[string]any{"events": "on"}, nil
	})
	if rec := do(s, http.MethodGet, "/admin/reload-config", "127.0.0.1:5000"); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
		t.Fatalf("GET = %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := do(s, http.MethodPost, "/admin/reload-config", "203.0.113.9:5000"); rec.Code != http.StatusForbidden {
		t.Fatalf("a remote caller = %d, want 403", rec.Code)
	}
	if rec := do(s, http.MethodPost, "/admin/reload-config", "not-an-address"); rec.Code != http.StatusForbidden {
		t.Fatalf("an address that cannot be read = %d, want 403", rec.Code)
	}
	if calls != 0 {
		t.Fatalf("the reloader ran %d times for refused requests", calls)
	}
	rec := do(s, http.MethodPost, "/admin/reload-config", "127.0.0.1:5000")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"reloaded":true`) || calls != 1 {
		t.Fatalf("a local POST = %d %s (calls %d)", rec.Code, rec.Body.String(), calls)
	}
	if rec := do(s, http.MethodPost, "/admin/reload-config", "[::1]:5000"); rec.Code != http.StatusOK {
		t.Fatalf("the IPv6 loopback = %d, want 200", rec.Code)
	}
}

func TestReloadConfig_AFileThatIsNotValidKeepsThePreviousValues(t *testing.T) {
	s := New(dispatcher.NewEngine())
	s.SetConfigReloader(func() (map[string]any, error) { return nil, errors.New("events.buffer is out of range") })
	rec := do(s, http.MethodPost, "/admin/reload-config", "127.0.0.1:5000")
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "events.buffer is out of range") ||
		!strings.Contains(rec.Body.String(), "previous values") {
		t.Fatalf("an invalid file = %d %s", rec.Code, rec.Body.String())
	}
}

func TestHold_MethodsAndSaveFailures(t *testing.T) {
	store, err := sqlitestore.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	engine, err := dispatcher.NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.SetHoldEnabled(true); err != nil {
		t.Fatal(err)
	}
	s := New(engine)
	if rec := do(s, http.MethodGet, "/dispatch/hold", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"held":false`) {
		t.Fatalf("GET hold = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(s, http.MethodDelete, "/dispatch/hold", ""); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("DELETE hold = %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := do(s, http.MethodGet, "/dispatch/release", ""); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
		t.Fatalf("GET release = %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	store.Close()
	if rec := do(s, http.MethodPost, "/dispatch/hold", ""); rec.Code != http.StatusServiceUnavailable || !engine.Held() {
		t.Fatalf("a hold that cannot be saved = %d (held %v), want 503 and held", rec.Code, engine.Held())
	}
	if rec := do(s, http.MethodPost, "/dispatch/release", ""); rec.Code != http.StatusServiceUnavailable || !engine.Held() {
		t.Fatalf("a release that cannot be saved = %d (held %v), want 503 and still held", rec.Code, engine.Held())
	}
}

func TestStopRoutes_AreOffWithoutReplanningAndKnowTheirMethods(t *testing.T) {
	off := New(dispatcher.NewEngine())
	for _, path := range []string{"/jobs/stop-requests", "/jobs/stop-ack"} {
		if rec := do(off, http.MethodGet, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s with replanning off = %d, want 404", path, rec.Code)
		}
	}
	if rec := do(off, http.MethodGet, "/jobs/stop-acks", ""); rec.Code != http.StatusNotFound {
		t.Errorf("stop-acks with the proof off = %d, want 404", rec.Code)
	}
	engine := dispatcher.NewEngine()
	engine.SetReplan(dispatcher.ReplanConfig{Enabled: true})
	on := New(engine)
	if rec := do(on, http.MethodGet, "/jobs/stop-requests", ""); rec.Code != http.StatusOK {
		t.Errorf("GET stop-requests = %d, want 200", rec.Code)
	}
	if rec := do(on, http.MethodPost, "/jobs/stop-requests", ""); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Errorf("POST stop-requests = %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := do(on, http.MethodGet, "/jobs/stop-ack", ""); rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "POST" {
		t.Errorf("GET stop-ack = %d, Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}
