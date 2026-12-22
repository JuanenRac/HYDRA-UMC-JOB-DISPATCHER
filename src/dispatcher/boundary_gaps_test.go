// HYDRA-UMC-JOB-DISPATCHER - src/dispatcher/boundary_gaps_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"errors"
	"net/url"
	"testing"
	"time"
)

func fptr(v float64) *float64 { return &v }
func iptr(v int) *int         { return &v }

func TestSetHeldAnnouncesOnlyARealChange(t *testing.T) {
	e := NewEngine()
	hub := eventsOn(t, nil)
	e.SetEvents(hub)
	if err := e.SetHoldEnabled(true); err != nil {
		t.Fatal(err)
	}
	steps := []bool{false, true, true, false, false}
	for _, held := range steps {
		if err := e.SetHeld(held); err != nil {
			t.Fatalf("SetHeld(%v): %v", held, err)
		}
	}
	replay, _, cancel := hub.Subscribe(0)
	defer cancel()
	if len(replay) != 2 || replay[0].Type != EventHeld || replay[1].Type != EventReleased {
		t.Fatalf("events = %+v, want one held then one released", replay)
	}
	for _, ev := range replay {
		if ev.JobID != "" {
			t.Fatalf("a queue event must carry no job id: %+v", ev)
		}
	}
}

func TestSetHeldThatCannotBeSavedStillAnnouncesTheHold(t *testing.T) {
	store := newHoldingStore()
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	hub := eventsOn(t, nil)
	e.SetEvents(hub)
	_ = e.SetHoldEnabled(true)
	store.saveErr = errors.New("read-only disk")
	if err := e.SetHeld(true); err == nil || !e.Held() {
		t.Fatalf("the hold must apply and report: err %v held %v", err, e.Held())
	}
	if err := e.SetHeld(false); err == nil || !e.Held() {
		t.Fatalf("the release must be refused: err %v held %v", err, e.Held())
	}
	replay, _, cancel := hub.Subscribe(0)
	defer cancel()
	if len(replay) != 1 || replay[0].Type != EventHeld {
		t.Fatalf("a refused release must announce nothing: %+v", replay)
	}
	if e.LastPersistError() == nil {
		t.Fatal("the failed save must be recorded")
	}
}

func TestSetETAClampsItsInputs(t *testing.T) {
	e := NewEngine()
	e.SetETA(ETAConfig{Enabled: true, DefaultDuration: -time.Second, Window: -3})
	if e.eta.DefaultDuration != 0 {
		t.Fatalf("a negative default duration must become 0, got %v", e.eta.DefaultDuration)
	}
	if e.eta.Window != DefaultETAWindow {
		t.Fatalf("a window of zero or less must become the default, got %d", e.eta.Window)
	}
	e.SetETA(ETAConfig{Enabled: true, Interval: IntervalConfig{Enabled: true}})
	if iv := e.eta.Interval; iv.LowPercentile != DefaultIntervalLow || iv.HighPercentile != DefaultIntervalHigh || iv.MinSamples != DefaultIntervalMinSamples {
		t.Fatalf("an interval with zero fields must take the defaults, got %+v", iv)
	}
	e.SetETA(ETAConfig{Enabled: true, Interval: IntervalConfig{Enabled: true, LowPercentile: 90, HighPercentile: 10, MinSamples: 5}})
	if iv := e.eta.Interval; iv.LowPercentile != DefaultIntervalLow || iv.HighPercentile != DefaultIntervalHigh || iv.MinSamples != DefaultIntervalMinSamples {
		t.Fatalf("an inverted range must fall back to the defaults, got %+v", iv)
	}
}

func TestIntervalConfigValidBoundaries(t *testing.T) {
	cases := []struct {
		name string
		c    IntervalConfig
		want bool
	}{
		{"zero is the defaults", IntervalConfig{}, true},
		{"low equals high", IntervalConfig{LowPercentile: 50, HighPercentile: 50}, false},
		{"low above high", IntervalConfig{LowPercentile: 80, HighPercentile: 20}, false},
		{"high above 100", IntervalConfig{LowPercentile: 10, HighPercentile: 101}, false},
		{"high exactly 100", IntervalConfig{LowPercentile: 10, HighPercentile: 100}, true},
		{"low below 0", IntervalConfig{LowPercentile: -1, HighPercentile: 50}, false},
		{"negative samples", IntervalConfig{MinSamples: -1}, false},
		{"one sample", IntervalConfig{MinSamples: 1}, true},
	}
	for _, tc := range cases {
		if got := tc.c.Valid(); got != tc.want {
			t.Errorf("%s: Valid() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMaintenanceSettingOverridesAndDefaults(t *testing.T) {
	if got := (FileConfig{}).MaintenanceSetting(); got.Enabled {
		t.Fatalf("an absent section must be off: %+v", got)
	}
	if got := (FileConfig{Maintenance: &MaintenanceSection{Enabled: false, Priority: iptr(9)}}).MaintenanceSetting(); got != (MaintenanceConfig{}) {
		t.Fatalf("a disabled section must give the zero setting: %+v", got)
	}
	def := (FileConfig{Maintenance: &MaintenanceSection{Enabled: true, RequiredTool: "grip", Location: "bay"}}).MaintenanceSetting()
	want := DefaultMaintenanceConfig()
	if !def.Enabled || def.Priority != want.Priority || def.MaxOpen != want.MaxOpen || def.Cooldown != want.Cooldown || def.ExpireAfter != want.ExpireAfter {
		t.Fatalf("missing fields must keep the defaults: %+v", def)
	}
	if def.RequiredTool != "grip" || def.Location != "bay" {
		t.Fatalf("tool and location must be copied: %+v", def)
	}
	set := (FileConfig{Maintenance: &MaintenanceSection{
		Enabled: true, Priority: iptr(7), MaxOpen: iptr(3), CooldownSeconds: fptr(1.5), ExpireSeconds: fptr(0),
	}}).MaintenanceSetting()
	if set.Priority != 7 || set.MaxOpen != 3 || set.Cooldown != 1500*time.Millisecond || set.ExpireAfter != 0 {
		t.Fatalf("explicit values must win, including a zero: %+v", set)
	}
}

func TestEventsSettingOverridesAndDefaults(t *testing.T) {
	if got := (FileConfig{}).EventsSetting(); got.Enabled {
		t.Fatalf("an absent section must be off: %+v", got)
	}
	if got := (FileConfig{Events: &EventsSection{Enabled: false, SSE: true}}).EventsSetting(); got.Enabled || got.SSE {
		t.Fatalf("a disabled section must give the zero setting: %+v", got)
	}
	def := (FileConfig{Events: &EventsSection{Enabled: true}}).EventsSetting()
	want := DefaultEventsConfig()
	if def.Buffer != want.Buffer || def.MaxAttempts != want.MaxAttempts || def.Timeout != want.Timeout || def.RetryDelay != want.RetryDelay || def.KeepAlive != want.KeepAlive {
		t.Fatalf("missing fields must keep the defaults: %+v", def)
	}
	got := (FileConfig{Events: &EventsSection{
		Enabled: true, SSE: true, Buffer: iptr(10), MaxAttempts: iptr(2), TimeoutSeconds: fptr(0.5), RetrySeconds: fptr(0), KeepAliveSeconds: fptr(3),
		AllowedHosts: []string{"hooks.example"},
		Webhooks:     []WebhookSection{{URL: "https://hooks.example/a", SecretEnv: "MARKER_ENV", Types: []string{EventDone}}},
	}}).EventsSetting()
	if !got.SSE || got.Buffer != 10 || got.MaxAttempts != 2 || got.Timeout != 500*time.Millisecond || got.RetryDelay != 0 || got.KeepAlive != 3*time.Second {
		t.Fatalf("explicit values must win: %+v", got)
	}
	if len(got.Webhooks) != 1 || got.Webhooks[0].URL != "https://hooks.example/a" || got.Webhooks[0].SecretEnv != "MARKER_ENV" || len(got.Webhooks[0].Types) != 1 {
		t.Fatalf("webhooks must be copied: %+v", got.Webhooks)
	}
}

func TestEventsConfigValidateBoundaries(t *testing.T) {
	base := func() EventsConfig {
		c := DefaultEventsConfig()
		c.Enabled = true
		return c
	}
	if err := (EventsConfig{}).Validate(); err != nil {
		t.Fatalf("a disabled setting is always valid: %v", err)
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("the defaults must be valid: %v", err)
	}
	bad := map[string]func(*EventsConfig){
		"buffer 0":          func(c *EventsConfig) { c.Buffer = 0 },
		"buffer too big":    func(c *EventsConfig) { c.Buffer = 100001 },
		"attempts 0":        func(c *EventsConfig) { c.MaxAttempts = 0 },
		"attempts too many": func(c *EventsConfig) { c.MaxAttempts = 21 },
		"timeout 0":         func(c *EventsConfig) { c.Timeout = 0 },
		"timeout over 60s":  func(c *EventsConfig) { c.Timeout = time.Minute + time.Nanosecond },
		"retry negative":    func(c *EventsConfig) { c.RetryDelay = -time.Nanosecond },
		"retry over 1h":     func(c *EventsConfig) { c.RetryDelay = time.Hour + time.Nanosecond },
		"keepalive 0":       func(c *EventsConfig) { c.KeepAlive = 0 },
	}
	for name, mutate := range bad {
		c := base()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	edges := map[string]func(*EventsConfig){
		"buffer 1":           func(c *EventsConfig) { c.Buffer = 1 },
		"buffer max":         func(c *EventsConfig) { c.Buffer = 100000 },
		"attempts 20":        func(c *EventsConfig) { c.MaxAttempts = 20 },
		"timeout exactly 60": func(c *EventsConfig) { c.Timeout = time.Minute },
		"retry 0":            func(c *EventsConfig) { c.RetryDelay = 0 },
		"retry exactly 1h":   func(c *EventsConfig) { c.RetryDelay = time.Hour },
	}
	for name, mutate := range edges {
		c := base()
		mutate(&c)
		if err := c.Validate(); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
}

func TestHostAllowedMatching(t *testing.T) {
	mustURL := func(s string) *url.URL {
		u, err := url.Parse(s)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	cases := []struct {
		name    string
		target  string
		allowed []string
		want    bool
	}{
		{"empty list", "https://a.example/x", nil, false},
		{"blank entries are skipped", "https://a.example/x", []string{"", "   "}, false},
		{"case and spaces", "https://A.Example/x", []string{"  a.EXAMPLE "}, true},
		{"host with the port named", "https://a.example:8443/x", []string{"a.example:8443"}, true},
		{"a bare host does not open another port", "https://a.example:8443/x", []string{"a.example"}, false},
		{"a port entry does not match a portless target", "https://a.example/x", []string{"a.example:443"}, false},
		{"another host", "https://b.example/x", []string{"a.example"}, false},
		{"a suffix is not a match", "https://evil-a.example/x", []string{"a.example"}, false},
	}
	for _, tc := range cases {
		if got := hostAllowed(mustURL(tc.target), tc.allowed); got != tc.want {
			t.Errorf("%s: hostAllowed = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMaintenanceDecisionsOnUnknownAndDecidedProposals(t *testing.T) {
	b, _, _ := newBoard(t, onConfig())
	if _, _, err := b.Approve("nope", "me"); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("approve of an unknown id = %v", err)
	}
	if _, err := b.Reject("nope", "me", "x"); !errors.Is(err, ErrUnknownProposal) {
		t.Fatalf("reject of an unknown id = %v", err)
	}
	p, _, err := b.Propose(ProposalInput{Source: "motor-1", Reason: "drift", Score: 2, Drift: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reject(p.ID, "me", "not now"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Approve(p.ID, "me"); !errors.Is(err, ErrProposalDecided) {
		t.Fatalf("approve after reject = %v", err)
	}
	if _, err := b.Reject(p.ID, "me", "again"); !errors.Is(err, ErrProposalDecided) {
		t.Fatalf("second reject = %v", err)
	}
}

func TestMaintenanceWithoutAnExpiryNeverExpires(t *testing.T) {
	cfg := onConfig()
	cfg.ExpireAfter = 0
	b, _, clock := newBoard(t, cfg)
	p, _, err := b.Propose(ProposalInput{Source: "motor-1", Reason: "drift", Score: 2, Drift: 1})
	if err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(10 * 365 * 24 * time.Hour)
	list := b.List(ProposalProposed)
	if len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("a proposal must stay open when no expiry is set: %+v", list)
	}
}

func TestMaintenanceProposalExpiresJustAfterTheLimit(t *testing.T) {
	cfg := onConfig()
	cfg.ExpireAfter = time.Hour
	b, _, clock := newBoard(t, cfg)
	if _, _, err := b.Propose(ProposalInput{Source: "motor-1", Reason: "drift", Score: 2, Drift: 1}); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(time.Hour)
	if n := len(b.List(ProposalProposed)); n != 1 {
		t.Fatalf("at exactly the limit the proposal is still open, got %d open", n)
	}
	*clock = clock.Add(time.Second)
	if n := len(b.List(ProposalExpired)); n != 1 {
		t.Fatalf("after the limit the proposal must be expired, got %d expired", n)
	}
}

func TestDependencyShapeRefusals(t *testing.T) {
	cases := []struct {
		name string
		deps []string
		bad  bool
	}{
		{"none", nil, false},
		{"one", []string{"a"}, false},
		{"empty name", []string{""}, true},
		{"blank name", []string{"  "}, true},
		{"itself", []string{"me"}, true},
		{"duplicate", []string{"a", "a"}, true},
	}
	for _, tc := range cases {
		err := validateDependencyShape("me", tc.deps)
		if tc.bad && !errors.Is(err, ErrInvalidJob) {
			t.Errorf("%s: want ErrInvalidJob, got %v", tc.name, err)
		}
		if !tc.bad && err != nil {
			t.Errorf("%s: unexpected %v", tc.name, err)
		}
	}
}
