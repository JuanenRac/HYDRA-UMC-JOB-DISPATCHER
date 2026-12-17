// HYDRA-UMC-JOB-DISPATCHER - src/dispatcher/hold_and_config_gaps_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"errors"
	"testing"
	"time"
)

// holdingStore is a Store that also keeps the hold, and can be told to fail.
type holdingStore struct {
	*recordingStore
	held             bool
	saved            []bool
	saveErr, loadErr error
}

func newHoldingStore() *holdingStore { return &holdingStore{recordingStore: newRecordingStore()} }

func (s *holdingStore) SaveHold(held bool) error {
	s.saved = append(s.saved, held)
	if s.saveErr != nil {
		return s.saveErr
	}
	s.held = held
	return nil
}

func (s *holdingStore) LoadHold() (bool, error) { return s.held, s.loadErr }

func TestHoldWithoutAStoreWorksInMemory(t *testing.T) {
	e := NewEngine()
	if e.HoldEnabled() || e.Held() {
		t.Fatal("a new engine must have no hold")
	}
	if err := e.SetHoldEnabled(true); err != nil {
		t.Fatalf("SetHoldEnabled: %v", err)
	}
	if !e.HoldEnabled() || e.Held() {
		t.Fatal("the hold exists now but nothing is held")
	}
	if err := e.SetHeld(true); err != nil || !e.Held() {
		t.Fatalf("SetHeld(true) = %v, held %v", err, e.Held())
	}
	if err := e.SetHeld(false); err != nil || e.Held() {
		t.Fatalf("SetHeld(false) = %v, held %v", err, e.Held())
	}
}

func TestHoldComesBackFromTheStoreOnlyWhileTheFeatureIsOn(t *testing.T) {
	store := newHoldingStore()
	store.held = true
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	if e.Held() {
		t.Fatal("the hold must not apply before the feature is switched on")
	}
	if err := e.SetHoldEnabled(true); err != nil || !e.Held() {
		t.Fatalf("after switching on: err %v, held %v", err, e.Held())
	}
	if err := e.SetHoldEnabled(false); err != nil || e.Held() || e.HoldEnabled() {
		t.Fatalf("after switching off: err %v, held %v, enabled %v", err, e.Held(), e.HoldEnabled())
	}
}

func TestHoldThatCannotBeLoadedIsReported(t *testing.T) {
	store := newHoldingStore()
	store.loadErr = errors.New("disk gone")
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.SetHoldEnabled(true); err == nil {
		t.Fatal("a hold that cannot be read must be an error")
	}
}

func TestHoldIsSavedOnEveryChange(t *testing.T) {
	store := newHoldingStore()
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	_ = e.SetHoldEnabled(true)
	_ = e.SetHeld(true)
	_ = e.SetHeld(false)
	if len(store.saved) != 2 || !store.saved[0] || store.saved[1] {
		t.Fatalf("saved values = %v, want [true false]", store.saved)
	}
}

func TestAHoldThatCannotBeSavedStaysAndAReleaseThatCannotBeSavedIsRefused(t *testing.T) {
	store := newHoldingStore()
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	_ = e.SetHoldEnabled(true)
	store.saveErr = errors.New("read-only disk")
	if err := e.SetHeld(true); err == nil || !e.Held() {
		t.Fatalf("a hold that cannot be saved must apply and report: err %v, held %v", err, e.Held())
	}
	if err := e.SetHeld(false); err == nil || !e.Held() {
		t.Fatalf("a release that cannot be saved must be refused: err %v, held %v", err, e.Held())
	}
}

func TestReplanIsOffUntilConfigured(t *testing.T) {
	e := NewEngine()
	if e.ReplanEnabled() {
		t.Fatal("replanning must be off by default")
	}
	e.SetReplan(ReplanConfig{Enabled: true})
	if !e.ReplanEnabled() {
		t.Fatal("replanning must be on once configured")
	}
	e.SetReplan(ReplanConfig{})
	if e.ReplanEnabled() {
		t.Fatal("the zero value switches replanning off")
	}
}

func TestToolCatalogKnows(t *testing.T) {
	var none *ToolCatalog
	if !none.Knows("anything") {
		t.Error("no catalog means every tool is known")
	}
	c := NewToolCatalog([]string{"PnP", " Weld ", ""})
	for tool, want := range map[string]bool{"": true, "PnP": true, "Weld": true, "pnp": false, "Glue": false} {
		if got := c.Knows(tool); got != want {
			t.Errorf("Knows(%q) = %v, want %v", tool, got, want)
		}
	}
	if names := c.Names(); len(names) != 2 || names[0] != "PnP" || names[1] != "Weld" {
		t.Errorf("Names = %v", names)
	}
	if none.Names() != nil {
		t.Error("a nil catalog has no names")
	}
}

func holdFloat(v float64) *float64 { return &v }
func holdInt(v int) *int           { return &v }

func TestHealthGRPCSectionValidate(t *testing.T) {
	var absent *HealthGRPCSection
	if err := absent.Validate(); err != nil {
		t.Errorf("an absent section is valid: %v", err)
	}
	if err := (&HealthGRPCSection{Enabled: false, MaxConnections: holdInt(0)}).Validate(); err != nil {
		t.Errorf("a disabled section is not checked: %v", err)
	}
	if err := (&HealthGRPCSection{Enabled: true}).Validate(); err != nil {
		t.Errorf("an enabled section with the defaults is valid: %v", err)
	}
	bad := []HealthGRPCSection{
		{Enabled: true, MaxConnections: holdInt(0)},
		{Enabled: true, MaxConnections: holdInt(1025)},
		{Enabled: true, MaxWatchers: holdInt(0)},
		{Enabled: true, MaxWatchers: holdInt(5000)},
		{Enabled: true, WatchIntervalSeconds: holdFloat(0.05)},
		{Enabled: true, WatchIntervalSeconds: holdFloat(61)},
		{Enabled: true, KeepaliveSeconds: holdFloat(0.5)},
		{Enabled: true, KeepaliveSeconds: holdFloat(3601)},
	}
	for i := range bad {
		if err := bad[i].Validate(); err == nil {
			t.Errorf("case %d: %+v was accepted", i, bad[i])
		}
	}
	good := HealthGRPCSection{Enabled: true, MaxConnections: holdInt(1024), MaxWatchers: holdInt(1),
		WatchIntervalSeconds: holdFloat(0.1), KeepaliveSeconds: holdFloat(3600)}
	if err := good.Validate(); err != nil {
		t.Errorf("the edges of every range are valid: %v", err)
	}
}

func TestMissionStateSetting(t *testing.T) {
	getenv := func(name string) string {
		return map[string]string{"BROKER_USER": "operator", "BROKER_PASS": "from-the-environment"}[name]
	}
	if got := (FileConfig{}).MissionStateSetting(getenv); got.Enabled {
		t.Error("an absent section is off")
	}
	if got := (FileConfig{MissionState: &MissionStateSection{Enabled: false, URL: "mqtt://x"}}).MissionStateSetting(getenv); got.Enabled {
		t.Error("a disabled section is off")
	}
	defaults := FileConfig{MissionState: &MissionStateSection{Enabled: true, URL: "mqtt://broker:1883"}}.MissionStateSetting(getenv)
	if !defaults.Enabled || defaults.URL != "mqtt://broker:1883" || defaults.Topic != StateTopic ||
		defaults.Interval != 5*time.Second || defaults.Refresh != 60*time.Second || defaults.User != "" || defaults.Password != "" {
		t.Errorf("defaults = %+v", defaults)
	}
	custom := FileConfig{MissionState: &MissionStateSection{
		Enabled: true, URL: "mqtts://broker:8883", Topic: "plant/queue", UserEnv: "BROKER_USER", PasswordEnv: "BROKER_PASS",
		IntervalSeconds: holdFloat(2), RefreshSeconds: holdFloat(30),
	}}.MissionStateSetting(getenv)
	if custom.Topic != "plant/queue" || custom.Interval != 2*time.Second || custom.Refresh != 30*time.Second ||
		custom.User != "operator" || custom.Password != "from-the-environment" {
		t.Errorf("custom = %+v", custom)
	}
}
