// HYDRA-UMC-JOB-DISPATCHER - test of the event stream under a read timeout
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package api

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

func TestTheEventStreamOutlivesTheReadTimeout(t *testing.T) {
	cfg := dispatcher.DefaultEventsConfig()
	cfg.Enabled, cfg.SSE = true, true
	hub, err := dispatcher.NewEventHub(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	hub.StartAt(1000)
	s := New(dispatcher.NewEngine())
	s.SetEvents(hub)
	srv := httptest.NewUnstartedServer(s)
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Start()
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	time.Sleep(600 * time.Millisecond)
	hub.Publish("done", "j1", "r1", 1)
	lines := bufio.NewScanner(resp.Body)
	for lines.Scan() {
		if strings.HasPrefix(lines.Text(), "id: ") {
			if lines.Text() != "id: 1001" {
				t.Fatalf("got %q", lines.Text())
			}
			return
		}
	}
	t.Fatalf("the stream ended without the event: %v", lines.Err())
}
