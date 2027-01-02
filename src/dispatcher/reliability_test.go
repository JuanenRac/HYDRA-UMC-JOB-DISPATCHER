// HYDRA-UMC-JOB-DISPATCHER - tests of saving, confirmed stops and repeated reports
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"errors"
	"testing"
	"time"
)

type flakyStore struct {
	*recordingStore
	failing bool
}

func (s *flakyStore) SaveJob(r JobRecord) error {
	if s.failing {
		return errors.New("disk full")
	}
	return s.recordingStore.SaveJob(r)
}

func (s *flakyStore) SaveBatch(jobs []JobRecord, robots []Robot) error {
	if s.failing {
		return errors.New("disk full")
	}
	return s.recordingStore.SaveBatch(jobs, robots)
}

func TestALostCancellationIsWrittenAgain(t *testing.T) {
	store := &flakyStore{recordingStore: newRecordingStore()}
	e, err := NewEngineWithStore(store)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.AddJob(Job{ID: "j1"}); err != nil {
		t.Fatal(err)
	}
	store.failing = true
	if err := e.CancelJob("j1"); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("cancel with a failing store: %v", err)
	}
	store.failing = false
	// an unrelated write succeeds: it must neither hide the loss nor leave it unwritten
	e.UpsertRobot(Robot{ID: "r1", Available: false})
	if store.jobs["j1"].Status != StatusCancelled {
		t.Fatalf("the cancellation was never written: %q", store.jobs["j1"].Status)
	}
	if err := e.LastPersistError(); err != nil {
		t.Fatalf("still degraded: %v", err)
	}
}

func TestARepeatedReportOfTheSameAttemptIsAccepted(t *testing.T) {
	e := NewEngine()
	e.UpsertRobot(Robot{ID: "r1", Available: true})
	_ = e.AddJob(Job{ID: "j1"})
	e.DispatchOnce()
	if err := e.CompleteJobAttempt("j1", true, "r1", 1); err != nil {
		t.Fatal(err)
	}
	if err := e.CompleteJobAttempt("j1", true, "r1", 1); err != nil {
		t.Fatalf("the repeat: %v", err)
	}
	if err := e.CompleteJobAttempt("j1", false, "r1", 1); !errors.Is(err, ErrJobNotAssigned) {
		t.Fatalf("a contradicting report: %v", err)
	}
	if e.Robots()[0].Load != 1 {
		t.Fatal("the repeat was counted")
	}
}

func TestANewRobotStartsLevelWithTheOthers(t *testing.T) {
	e := NewEngine()
	e.UpsertRobot(Robot{ID: "old", Available: true})
	e.robots["old"].Load = 40
	e.UpsertRobot(Robot{ID: "new", Available: true})
	if got := e.robots["new"].Load; got != 40 {
		t.Fatalf("Load = %d", got)
	}
}

func TestAProposalJobOnlyGoesToItsRobot(t *testing.T) {
	e := NewEngine()
	e.UpsertRobot(Robot{ID: "a", Available: true})
	_ = e.AddJob(Job{ID: "j1", ExpectedRobot: "b"})
	if got := e.DispatchOnce(); len(got) != 0 {
		t.Fatalf("given to another robot: %v", got)
	}
	e.UpsertRobot(Robot{ID: "b", Available: true})
	if got := e.DispatchOnce(); len(got) != 1 || got[0].RobotID != "b" {
		t.Fatalf("assignments: %v", got)
	}
}

func runningJob(t *testing.T, cfg ReplanConfig) *Engine {
	t.Helper()
	e := NewEngine()
	e.SetReplan(cfg)
	e.UpdateRobot(RobotUpdate{ID: "r1", Available: ptr(true), StopCapable: ptr(true)})
	_ = e.AddJob(Job{ID: "j1"})
	if len(e.DispatchOnce()) != 1 {
		t.Fatal("not dispatched")
	}
	return e
}

func ptr[T any](v T) *T { return &v }

func TestAFaultedRobotIsAskedToStopBeforeItsJobIsGivenAway(t *testing.T) {
	e := runningJob(t, ReplanConfig{Enabled: true, OnStale: true, OnFault: true})
	now := time.Now()
	e.now = func() time.Time { return now }
	e.UpdateRobot(RobotUpdate{ID: "r1", Available: ptr(false)})
	if j, _ := e.Job("j1"); j.Status != StatusAssigned {
		t.Fatalf("requeued without a stop: %q", j.Status)
	}
	if len(e.StopRequests()) != 1 {
		t.Fatal("no stop request")
	}
	now = now.Add(time.Hour)
	e.UpdateRobot(RobotUpdate{ID: "r1", Available: ptr(false)})
	if res := e.DetectStaleAssignmentsStop(2 * time.Minute); len(res.Unknown) != 1 {
		t.Fatalf("an unacknowledged stop: %+v", res)
	}
}

func TestCancellingARunningJobWaitsForTheStop(t *testing.T) {
	e := runningJob(t, ReplanConfig{Enabled: true, CancelInFlight: true})
	if err := e.CancelJob("j1"); !errors.Is(err, ErrStopRequested) {
		t.Fatalf("cancel: %v", err)
	}
	e.DetectStaleAssignmentsStop(time.Hour)
	reqs := e.StopRequests()
	if len(reqs) != 1 || !reqs[0].Cancel || e.Robots()[0].Available {
		t.Fatalf("requests %+v", reqs)
	}
	if err := e.AckStop("r1", "j1"); err != nil {
		t.Fatal(err)
	}
	if j, _ := e.Job("j1"); j.Status != StatusCancelled {
		t.Fatalf("status %q", j.Status)
	}
}

func TestCancellingARunningJobIsRefusedWhenOff(t *testing.T) {
	e := runningJob(t, ReplanConfig{Enabled: true})
	if err := e.CancelJob("j1"); !errors.Is(err, ErrJobInFlight) {
		t.Fatalf("cancel: %v", err)
	}
}

func TestTheStateNamesTheUnknownJobsAndItsTime(t *testing.T) {
	e := runningJob(t, ReplanConfig{})
	e.now = func() time.Time { return time.Now().Add(time.Hour) }
	e.DetectStaleAssignments(time.Minute)
	s := e.State()
	if len(s.UnknownByRobot["r1"]) != 1 || s.GeneratedAtMs == 0 {
		t.Fatalf("state %+v", s)
	}
}

func TestSilentControllersCostOneTimeoutTogether(t *testing.T) {
	e := NewEngine()
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		e.UpsertRobot(Robot{ID: id, Available: true})
	}
	cfg := ToolConfirmConfig{Enabled: true, TTL: time.Minute, OnUnconfirmed: UnconfirmedAllow}
	if err := e.SetToolConfirmation(cfg, func(string) (string, error) {
		time.Sleep(300 * time.Millisecond)
		return "", errors.New("silent")
	}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	e.ConfirmTools()
	if took := time.Since(start); took > 1500*time.Millisecond {
		t.Fatalf("took %s", took)
	}
}

func TestClosedProposalsLeaveTheList(t *testing.T) {
	b := NewMaintenanceBoard(NewEngine())
	now := time.Now()
	b.now = func() time.Time { return now }
	cfg := DefaultMaintenanceConfig()
	cfg.Enabled = true
	b.SetConfig(cfg)
	p, _, err := b.Propose(ProposalInput{Source: "r1", Reason: "drift"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Reject(p.ID, "me", "no"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	if got := b.List(""); len(got) != 0 {
		t.Fatalf("still listed: %+v", got)
	}
}
