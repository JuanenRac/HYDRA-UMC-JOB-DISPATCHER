// HYDRA-UMC-JOB-DISPATCHER - tests of what survives a restart
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package sqlitestore

import (
	"path/filepath"
	"testing"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

func TestWhatARobotDeclaredAndWhereAJobMayGoSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "q.sqlite3")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveRobot(dispatcher.Robot{ID: "r1", StopCapable: true, SelfReportedUnavailable: true}); err != nil {
		t.Fatal(err)
	}
	if s.durable != 0 {
		t.Fatal("a heartbeat paid for a durable commit")
	}
	if err := s.SaveJob(dispatcher.JobRecord{Job: dispatcher.Job{ID: "j1", ExpectedRobot: "r1", Status: dispatcher.StatusPending}}); err != nil {
		t.Fatal(err)
	}
	if s.durable != 1 {
		t.Fatalf("durable commits = %d", s.durable)
	}
	s.SetDurableJobs(false)
	if err := s.SaveHold(true); err != nil || s.durable != 1 {
		t.Fatalf("switched off: %v, %d", err, s.durable)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	jobs, robots, err := s.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !robots[0].StopCapable || !robots[0].SelfReportedUnavailable || jobs[0].ExpectedRobot != "r1" {
		t.Fatalf("lost: %+v %+v", robots[0], jobs[0])
	}
}

func TestReusingTheIDOfAnArchivedJobKeepsTheHistory(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	old := dispatcher.JobRecord{Job: dispatcher.Job{ID: "j1", Status: dispatcher.StatusDone}}
	if err := s.SaveJob(old); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveJobs([]string{"j1"}, 5000); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveJob(dispatcher.JobRecord{Job: dispatcher.Job{ID: "j1", Status: dispatcher.StatusPending}}); err != nil {
		t.Fatal(err)
	}
	archived, total, err := s.LoadArchived(0, 0)
	if err != nil || total != 1 || archived[0].Status != dispatcher.StatusDone {
		t.Fatalf("history: %v %d %+v", err, total, archived)
	}
}
