// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testReleaseKey = "release-key-of-the-test-0123456789"

func approvedOperation(t *testing.T, proof any) []byte {
	t.Helper()
	params := map[string]any{"requires_approval": true, "fingerprint": "f1"}
	if proof != nil {
		params["approval_proof"] = proof
	}
	body, err := json.Marshal(map[string]any{"schema_version": "1.0", "operation_id": "plan-a", "status": "received", "params": params})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func testProof(id string, expires time.Time) approvalProof {
	p := approvalProof{OperationID: id, PlanFingerprint: "f1", ApprovedBy: "ana", ExpiresAtMs: expires.UnixMilli()}
	p.Signature = signRelease([]byte(testReleaseKey), p)
	return p
}

func TestAnOperationThatRequiresApprovalNeedsASignedProof(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.key")
	if err := os.WriteFile(path, []byte(testReleaseKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := testProof("plan-a", time.Now().Add(time.Minute))
	t.Setenv(releaseKeyEnv, "")
	if _, err := submitFromBody(approvedOperation(t, good)); err == nil {
		t.Fatal("taken with no key configured")
	}
	t.Setenv(releaseKeyEnv, path)
	forged := good
	forged.ApprovedBy = "eve"
	for name, proof := range map[string]any{
		"no proof":     nil,
		"forged":       forged,
		"expired":      testProof("plan-a", time.Now().Add(-time.Second)),
		"too long":     testProof("plan-a", time.Now().Add(2*time.Hour)),
		"another task": testProof("plan-b", time.Now().Add(time.Minute)),
	} {
		if _, err := submitFromBody(approvedOperation(t, proof)); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
	if req, err := submitFromBody(approvedOperation(t, good)); err != nil || req.ID != "plan-a" {
		t.Fatalf("a good proof was refused: %v", err)
	}
}

// The same vector is checked by the planner that signs and by the orchestrator.
func TestTheReleaseSignatureMatchesTheCommonVector(t *testing.T) {
	p := approvalProof{OperationID: "plan-a", PlanFingerprint: "f1", ApprovedBy: "ana", ExpiresAtMs: 1000}
	if got := signRelease([]byte(testReleaseKey), p); got != "4a3fd608cf4bc972c9ecaf85a5331f19e4827e82788ec799b7049c90c9a6279c" {
		t.Fatalf("signature %s", got)
	}
}
