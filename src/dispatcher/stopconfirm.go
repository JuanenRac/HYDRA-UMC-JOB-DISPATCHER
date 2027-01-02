// HYDRA-UMC-JOB-DISPATCHER - confirmed stop before a job of a silent robot is given to another one
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// DefaultStopAckTimeout is how long a stop request waits for its acknowledgement when the
// configuration does not say (replan.stop_ack_timeout_seconds).
const DefaultStopAckTimeout = 30 * time.Second

// A robot that is silent is not necessarily stopped: it may still be executing the job. When
// replanning for silent robots is on and the robot declared that it can confirm a stop
// (Robot.StopCapable), the dispatcher does not hand its job to another robot at once. It records a
// stop request (listed by StopRequests, for the bridge of the robot to deliver) and waits for the
// robot's acknowledgement (AckStop) for at most the configured time:
//
//   - acknowledged: the job goes back to the queue (a confirmed stop is safe at any moment, so a
//     late acknowledgement counts too);
//   - not acknowledged in time and AllowUnconfirmed off (the default): the job becomes "unknown",
//     as when replanning is off, and stays that way until an operator or a late acknowledgement
//     resolves it;
//   - not acknowledged in time and AllowUnconfirmed on: the job goes back to the queue anyway.
//
// A silent robot that did not declare the capability cannot be asked and keeps the plain replanning
// behaviour: its job goes back to the queue.

// ErrNoStopRequest is returned by AckStop when no stop request is open for the job.
var ErrNoStopRequest = errors.New("no stop request is open for that job")

// StopRequest is one request to a silent robot to stop the job it was given.
type StopRequest struct {
	JobID         string `json:"jobId"`
	RobotID       string `json:"robotId"`
	RequestedAtMs int64  `json:"requestedAtMs"`
	// Expired is true once the acknowledgement did not arrive in time (the job is then unknown, or was
	// sent back to the queue under AllowUnconfirmed).
	Expired bool `json:"expired"`
	// Attempt is the attempt of the job this request is for; the acknowledgement may name it so that a late
	// or repeated acknowledgement of an earlier assignment is not taken for the stop of this one.
	Attempt int `json:"attempt"`
	// Cancel is true when the stop was asked for to cancel the job.
	Cancel bool `json:"cancel,omitempty"`
}

type stopRequest struct {
	robotID   string
	attempt   int
	at        time.Time
	timeoutAt time.Time
	expired   bool
	// cancel marks a request made to cancel the job: the confirmed stop ends it instead of sending it back to the queue.
	cancel bool
}

// StaleResult is the answer of DetectStaleAssignmentsStop.
type StaleResult struct {
	// Unknown: jobs just marked "unknown".
	Unknown []string
	// Requeued: jobs that went back to the queue.
	Requeued []string
	// StopRequested: jobs for which a stop request was just made and whose acknowledgement is awaited.
	StopRequested []string
}

type stopDecision int

const (
	stopRequeue stopDecision = iota
	stopRequested
	stopWaiting
	stopUnknown
)

func (e *Engine) stopAckTimeoutLocked() time.Duration {
	if e.replan.StopAckTimeout > 0 {
		return e.replan.StopAckTimeout
	}
	return DefaultStopAckTimeout
}

// stopDecisionLocked decides what the sweep does with the assigned job of a silent robot while
// replanning for silent robots is on. Caller must hold e.mu.
func (e *Engine) stopDecisionLocked(j *Job, now time.Time) stopDecision {
	robot := e.robots[j.AssignedRobot]
	if robot == nil || !robot.StopCapable {
		return stopRequeue
	}
	req := e.stopReq[j.ID]
	if req != nil && (req.robotID != j.AssignedRobot || req.attempt != j.Attempt) {
		req = nil // a request of an earlier assignment of this job
	}
	if req == nil {
		if e.stopReq == nil {
			e.stopReq = map[string]*stopRequest{}
		}
		e.stopReq[j.ID] = &stopRequest{robotID: j.AssignedRobot, attempt: j.Attempt, at: now, timeoutAt: now.Add(e.stopAckTimeoutLocked())}
		return stopRequested
	}
	if now.Before(req.timeoutAt) {
		return stopWaiting
	}
	req.expired = true
	if e.replan.AllowUnconfirmed && !req.cancel {
		return stopRequeue
	}
	return stopUnknown
}

// requeueOrStopLocked handles the jobs of a robot that reports itself faulted. A robot that can confirm a stop is asked to first (the
// sweep then treats the request as for a silent robot); any other has its jobs sent back to the queue at once. Caller must hold e.mu.
func (e *Engine) requeueOrStopLocked(robot *Robot, jobs []*Job) {
	if !robot.StopCapable {
		e.requeueAllLocked(jobs)
		return
	}
	now := e.now()
	for _, j := range jobs {
		e.stopDecisionLocked(j, now)
	}
}

// StopRequests lists the open stop requests (including those that expired without acknowledgement
// and whose job is still unknown), in job order.
func (e *Engine) StopRequests() []StopRequest {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := []StopRequest{}
	for id, r := range e.stopReq {
		j, ok := e.jobs[id]
		if !ok || (j.Status != StatusAssigned && j.Status != StatusUnknown) || j.AssignedRobot != r.robotID {
			continue
		}
		out = append(out, StopRequest{JobID: id, RobotID: r.robotID, RequestedAtMs: r.at.UnixMilli(), Expired: r.expired, Attempt: r.attempt, Cancel: r.cancel})
	}
	sort.Slice(out, func(i, k int) bool { return out[i].JobID < out[k].JobID })
	return out
}

// AckStop records that the robot confirmed it stopped the job: the job goes back to the queue, and
// the robot stays held unavailable until its own next heartbeat. It works for a job still assigned
// and for one that already became "unknown" because the acknowledgement was late. Only while
// replanning is on (ErrReplanOff), for a known job (ErrUnknownJob), given to that robot
// (ErrRobotMismatch) and with an open request (ErrNoStopRequest).
func (e *Engine) AckStop(robotID, jobID string) error {
	return e.AckStopAttempt(robotID, jobID, 0)
}

// AckStopAttempt is AckStop for an acknowledgement that names the attempt it confirms. An attempt other than
// the one of the open request is refused (ErrNoStopRequest), so a late or repeated acknowledgement of an earlier
// assignment of the same job to the same robot is not taken for the stop of the current one. 0 means the
// acknowledgement does not say which attempt (bridges that predate the field): it is matched as before.
func (e *Engine) AckStopAttempt(robotID, jobID string, attempt int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.replan.Enabled {
		return ErrReplanOff
	}
	j, ok := e.jobs[jobID]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownJob, jobID)
	}
	if j.AssignedRobot != "" && j.AssignedRobot != robotID {
		return fmt.Errorf("%w: job %q is assigned to %q, not %q", ErrRobotMismatch, jobID, j.AssignedRobot, robotID)
	}
	req := e.stopReq[jobID]
	if (j.Status != StatusAssigned && j.Status != StatusUnknown) || req == nil || req.robotID != robotID || req.attempt != j.Attempt {
		return fmt.Errorf("%w: %q", ErrNoStopRequest, jobID)
	}
	if attempt != 0 && attempt != req.attempt {
		return fmt.Errorf("%w: %q (the acknowledgement is for attempt %d, the open request for attempt %d)", ErrNoStopRequest, jobID, attempt, req.attempt)
	}
	if e.replan.PersistStopAcks {
		// the proof is written before the job goes back to the queue: if it cannot be kept the acknowledgement is refused and the robot sends it again
		rec := StopAckRecord{JobID: jobID, RobotID: robotID, Attempt: req.attempt, AtMs: e.now().UnixMilli()}
		if acks, ok := e.store.(StopAckStore); ok {
			if err := acks.SaveStopAck(rec); err != nil {
				return fmt.Errorf("keeping the stop acknowledgement: %w", err)
			}
		}
		e.noteStopAckLocked(rec)
	}
	if req.cancel {
		e.cancelStoppedLocked(j)
		return nil
	}
	e.requeueAllLocked([]*Job{j})
	return nil
}

// cancelStoppedLocked ends a job whose robot confirmed the stop asked for a cancellation. The robot is held unavailable until its
// own next heartbeat, as for any other confirmed stop. Caller must hold e.mu.
func (e *Engine) cancelStoppedLocked(j *Job) {
	e.beginBatchLocked()
	var robotErr error
	if robot, ok := e.robots[j.AssignedRobot]; ok {
		robot.Available = false
		robot.SelfReportedUnavailable = true
		robotErr = e.persistRobotLocked(robot)
	}
	delete(e.stopReq, j.ID)
	j.Status = StatusCancelled
	j.AssignedRobot = ""
	j.CompletedAtMs = e.now().UnixMilli()
	jobErr := e.persistJobLocked(j)
	refreshErr := e.refreshBlocked()
	e.recordPersistOutcome(robotErr, jobErr, refreshErr, e.commitBatchLocked())
}

// requestCancelStopLocked opens the stop request of a cancellation, when that is switched on and the robot can confirm a stop.
// Caller must hold e.mu.
func (e *Engine) requestCancelStopLocked(j *Job) bool {
	robot := e.robots[j.AssignedRobot]
	if !e.replan.Enabled || !e.replan.CancelInFlight || robot == nil || !robot.StopCapable {
		return false
	}
	now := e.now()
	if req := e.stopReq[j.ID]; req != nil && req.robotID == j.AssignedRobot && req.attempt == j.Attempt {
		req.cancel = true
		return true
	}
	if e.stopReq == nil {
		e.stopReq = map[string]*stopRequest{}
	}
	e.stopReq[j.ID] = &stopRequest{robotID: j.AssignedRobot, attempt: j.Attempt, at: now, timeoutAt: now.Add(e.stopAckTimeoutLocked()), cancel: true}
	return true
}

// StopAckRecord is one acknowledgement kept as proof that a robot stopped a job (attempt = the attempt that was stopped).
type StopAckRecord struct {
	JobID   string `json:"jobId"`
	RobotID string `json:"robotId"`
	Attempt int    `json:"attempt"`
	AtMs    int64  `json:"ackedAtMs"`
}

// StopAckStore is implemented by a Store that keeps the stop acknowledgements across a restart (used only with PersistStopAcks).
type StopAckStore interface {
	SaveStopAck(StopAckRecord) error
	LoadStopAcks() ([]StopAckRecord, error)
}

// noteStopAckLocked keeps the newest acknowledgement of a job. Caller must hold e.mu (or own the engine, as at start).
func (e *Engine) noteStopAckLocked(a StopAckRecord) {
	if e.stopAcks == nil {
		e.stopAcks = map[string]StopAckRecord{}
	}
	if old, ok := e.stopAcks[a.JobID]; !ok || a.Attempt >= old.Attempt {
		e.stopAcks[a.JobID] = a
	}
}

// StopAckProofEnabled reports whether the acknowledgements are kept and listed.
func (e *Engine) StopAckProofEnabled() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.replan.Enabled && e.replan.PersistStopAcks
}

// StopAcks lists the kept acknowledgements, in job order.
func (e *Engine) StopAcks() []StopAckRecord {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]StopAckRecord, 0, len(e.stopAcks))
	for _, a := range e.stopAcks {
		out = append(out, a)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].JobID < out[k].JobID })
	return out
}
