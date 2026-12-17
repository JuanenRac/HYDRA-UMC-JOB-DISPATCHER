// HYDRA-UMC-JOB-DISPATCHER - src/sqlitestore/sqlitestore_hold_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package sqlitestore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/JuanenRac/HYDRA-UMC-JOB-DISPATCHER/src/dispatcher"
)

func TestHold_ANewStoreHoldsNothing(t *testing.T) {
	store := openTestStore(t)
	held, err := store.LoadHold()
	if err != nil || held {
		t.Fatalf("LoadHold on a new store = %v, %v; want false, nil", held, err)
	}
}

func TestHold_TheLastSavedValueComesBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hold.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for _, want := range []bool{true, false, true} {
		if err := store.SaveHold(want); err != nil {
			t.Fatalf("SaveHold(%v): %v", want, err)
		}
		got, err := store.LoadHold()
		if err != nil || got != want {
			t.Fatalf("LoadHold after SaveHold(%v) = %v, %v", want, got, err)
		}
	}
	store.Close()
	again, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer again.Close()
	if got, err := again.LoadHold(); err != nil || !got {
		t.Fatalf("the hold did not survive a reopen: %v, %v", got, err)
	}
}

func TestClosedStore_TheOtherOperationsReportAnError(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	store.Close()
	jobs := []dispatcher.JobRecord{{Job: dispatcher.Job{ID: "j1"}}}
	robots := []dispatcher.Robot{{ID: "r1"}}
	if err := store.SaveBatch(jobs, robots); err == nil {
		t.Errorf("SaveBatch on a closed store returned nil")
	}
	if err := store.DeleteRobot("r1"); err == nil {
		t.Errorf("DeleteRobot on a closed store returned nil")
	}
	if err := store.ArchiveJobs([]string{"j1"}, 5); err == nil {
		t.Errorf("ArchiveJobs on a closed store returned nil")
	}
	if err := store.SaveStopAck(dispatcher.StopAckRecord{JobID: "j1", Attempt: 1, RobotID: "r1", AtMs: 1}); err == nil {
		t.Errorf("SaveStopAck on a closed store returned nil")
	}
	if err := store.SaveHold(true); err == nil {
		t.Errorf("SaveHold on a closed store returned nil")
	}
	if _, err := store.LoadHold(); err == nil {
		t.Errorf("LoadHold on a closed store returned nil")
	}
	if _, _, err := store.LoadArchived(0, 10); err == nil {
		t.Errorf("LoadArchived on a closed store returned nil")
	}
	if _, err := store.LoadStopAcks(); err == nil {
		t.Errorf("LoadStopAcks on a closed store returned nil")
	}
}

func TestArchiveJobs_RefusesATimeThatIsNotPositive(t *testing.T) {
	store := openTestStore(t)
	if err := store.ArchiveJobs([]string{"j1"}, 0); err == nil {
		t.Fatal("an archive time of 0 was accepted")
	}
	if err := store.ArchiveJobs(nil, 0); err != nil {
		t.Fatalf("archiving nothing must be a no-op, got %v", err)
	}
}

func TestOpen_RefusesWhatIsNotADatabase(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Error("a directory was opened as a database")
	}
	garbage := filepath.Join(t.TempDir(), "garbage.db")
	if err := os.WriteFile(garbage, []byte(strings.Repeat("not a sqlite database ", 400)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(garbage); err == nil {
		t.Error("a file of text was opened as a database")
	}
}

func TestDeleteRobot_RemovesOnlyThatRobot(t *testing.T) {
	store := openTestStore(t)
	for _, id := range []string{"a", "b"} {
		if err := store.SaveRobot(dispatcher.Robot{ID: id, Tool: "PnP", Available: true}); err != nil {
			t.Fatalf("SaveRobot: %v", err)
		}
	}
	if err := store.DeleteRobot("a"); err != nil {
		t.Fatalf("DeleteRobot: %v", err)
	}
	if err := store.DeleteRobot("missing"); err != nil {
		t.Fatalf("deleting an unknown robot must not fail: %v", err)
	}
	_, robots, err := store.LoadAll()
	if err != nil || len(robots) != 1 || robots[0].ID != "b" {
		t.Fatalf("robots after the delete = %+v, %v", robots, err)
	}
}
