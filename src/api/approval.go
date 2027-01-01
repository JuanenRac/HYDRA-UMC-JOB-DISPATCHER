// HYDRA-UMC-JOB-DISPATCHER - the signed approval of an operation that needs one
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package api

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// releaseKeyEnv names the file with the key the semantic planner signs its releases with.
const releaseKeyEnv = "HYDRA_UMC_RELEASE_KEY_FILE"

const (
	minReleaseKeyBytes = 16
	// the longest time a proof may still be valid for: its validity plus the tolerated difference of the clocks
	maxProofRemaining = time.Hour + 5*time.Second
)

// approvalProof is "params.approval_proof" of an operation: which task, who approved it and until when.
type approvalProof struct {
	OperationID     string `json:"operation_id"`
	PlanFingerprint string `json:"plan_fingerprint"`
	ApprovedBy      string `json:"approved_by"`
	ExpiresAtMs     int64  `json:"expires_at_ms"`
	Signature       string `json:"signature"`
}

// releaseMessage is what is signed: every field with its length in front, so no value can swallow its neighbour.
func releaseMessage(p approvalProof) []byte {
	var out bytes.Buffer
	for _, part := range []string{"hydra-umc-release-proof-v1", p.OperationID, p.PlanFingerprint, p.ApprovedBy, strconv.FormatInt(p.ExpiresAtMs, 10)} {
		out.WriteString(strconv.Itoa(len(part)))
		out.WriteByte(':')
		out.WriteString(part)
	}
	return out.Bytes()
}

func signRelease(key []byte, p approvalProof) string {
	mac := hmac.New(sha256.New, key)
	mac.Write(releaseMessage(p))
	return hex.EncodeToString(mac.Sum(nil))
}

// checkApproval refuses an operation whose params say it needs an approval and that does not carry a current, genuine one for this
// very task and plan. Every doubt is a refusal: with no key nothing that needs an approval is taken.
func checkApproval(operationID string, params map[string]any, now time.Time) error {
	required, present := params["requires_approval"]
	if !present || required == false {
		return nil
	}
	refuse := func(why string) error { return errors.New("operation: it requires an approval and " + why) }
	raw, ok := params["approval_proof"].(map[string]any)
	if !ok {
		return refuse("carries no approval_proof")
	}
	text := func(name string) string { value, _ := raw[name].(string); return value }
	expires, _ := raw["expires_at_ms"].(float64)
	proof := approvalProof{
		OperationID: text("operation_id"), PlanFingerprint: text("plan_fingerprint"), ApprovedBy: text("approved_by"),
		ExpiresAtMs: int64(expires), Signature: text("signature"),
	}
	path := os.Getenv(releaseKeyEnv)
	if path == "" {
		return refuse("no release key is configured (" + releaseKeyEnv + ")")
	}
	key, err := os.ReadFile(path)
	key = bytes.TrimSpace(key)
	if err != nil || len(key) < minReleaseKeyBytes {
		return refuse("the release key cannot be used")
	}
	if !hmac.Equal([]byte(signRelease(key, proof)), []byte(proof.Signature)) {
		return refuse("the signature does not match")
	}
	fingerprint, _ := params["fingerprint"].(string)
	if proof.OperationID != operationID || proof.PlanFingerprint == "" || proof.PlanFingerprint != fingerprint {
		return refuse("the proof is for another task")
	}
	if strings.TrimSpace(proof.ApprovedBy) == "" {
		return refuse("the proof names nobody")
	}
	remaining := time.UnixMilli(proof.ExpiresAtMs).Sub(now)
	if remaining <= 0 || remaining > maxProofRemaining {
		return refuse("the approval has expired")
	}
	return nil
}
