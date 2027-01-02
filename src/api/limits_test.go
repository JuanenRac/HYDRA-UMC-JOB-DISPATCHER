// HYDRA-UMC-JOB-DISPATCHER - tests of the limits of the API
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

func TestIdentifiersHaveALimit(t *testing.T) {
	s := New(dispatcher.NewEngine())
	long := strings.Repeat("a", 129)
	for path, body := range map[string]map[string]any{
		"/jobs":        {"id": long},
		"/jobs/submit": {"id": "j", "requiredTool": "a\nb"},
		"/robots":      {"id": long},
	} {
		if rec := post(t, s, path, body); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
	s.SetMaxIDLength(0)
	if rec := post(t, s, "/jobs", map[string]any{"id": long}); rec.Code != http.StatusCreated {
		t.Errorf("with the check off: %d", rec.Code)
	}
}
