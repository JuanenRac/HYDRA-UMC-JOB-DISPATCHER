// HYDRA-UMC-JOB-DISPATCHER - reload_board_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

func TestReload_TheMaintenanceSectionIsInstalledWhenABoardIsGiven(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dispatcher.json")
	engine := dispatcher.NewEngine()
	board := dispatcher.NewMaintenanceBoard(engine)
	reloader := newConfigReloader(path, engine, false, time.Minute, dispatcher.DefaultETAWindow).withBoard(board)

	writeConfig(t, path, `{"maintenance":{"enabled":true}}`)
	summary, err := reloader.Reload()
	if err != nil || !board.Enabled() || summary["maintenance"] != true {
		t.Fatalf("on: %v %v enabled %v", summary, err, board.Enabled())
	}
	writeConfig(t, path, `{}`)
	summary, err = reloader.Reload()
	if err != nil || board.Enabled() || summary["maintenance"] != false {
		t.Fatalf("off: %v %v enabled %v", summary, err, board.Enabled())
	}
}

func TestReload_AFileThatIsMissingChangesNothing(t *testing.T) {
	engine := dispatcher.NewEngine()
	reloader := newConfigReloader(filepath.Join(t.TempDir(), "missing.json"), engine, false, time.Minute, dispatcher.DefaultETAWindow)
	if summary, err := reloader.Reload(); err == nil || summary != nil {
		t.Fatalf("a file that does not exist = %v, %v", summary, err)
	}
}

func TestHostName(t *testing.T) {
	cases := map[string]string{
		"Localhost:8080": "localhost",
		"[::1]:8080":     "::1",
		"example.org.":   "example.org",
		"  EXAMPLE.org ": "example.org",
		"user@host":      "",
		"host/path":      "",
		"host?query":     "",
		"::1":            "",
		"":               "",
	}
	for input, want := range cases {
		if got := hostName(input); got != want {
			t.Errorf("hostName(%q) = %q, want %q", input, got, want)
		}
	}
}
