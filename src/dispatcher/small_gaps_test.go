// HYDRA-UMC-JOB-DISPATCHER - src/dispatcher/small_gaps_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestEventHubKeepsTheSettingItWasBuiltWith(t *testing.T) {
	cfg := EventsConfig{}
	hub, err := NewEventHub(cfg)
	if err != nil {
		t.Fatalf("NewEventHub: %v", err)
	}
	defer hub.Close()
	hub.Close()
	if got := hub.Config(); got.Enabled || got.SSE || len(got.Webhooks) != 0 {
		t.Fatalf("Config = %+v, want the setting that was given", got)
	}
}

func TestIsLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "LOCALHOST": true, "127.0.0.1": true, "127.8.9.1": true, "::1": true,
		"example.org": false, "10.1.2.3": false, "": false, "0.0.0.0": false,
	} {
		if got := isLoopbackHost(host); got != want {
			t.Errorf("isLoopbackHost(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestDecodeTokenPart(t *testing.T) {
	encode := func(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) }
	if claims, err := decodeTokenPart(encode(`{"role":"admin"}`)); err != nil || claims["role"] != "admin" {
		t.Fatalf("a valid part = %v, %v", claims, err)
	}
	if claims, err := decodeTokenPart(encode(`{"role":"admin"}`) + "=="); err != nil || claims["role"] != "admin" {
		t.Fatalf("padding must be accepted: %v, %v", claims, err)
	}
	for name, segment := range map[string]string{
		"not base64": "***", "not JSON": encode("hello"), "null": encode("null"), "an array": encode("[1,2]"), "empty": "",
	} {
		if _, err := decodeTokenPart(segment); err != errMalformedToken {
			t.Errorf("%s = %v, want the malformed token error", name, err)
		}
	}
}

func TestProposalVerifierSaysWhetherAProposalIsRequired(t *testing.T) {
	for _, require := range []bool{true, false} {
		v, err := NewProposalVerifier(ProposalVerifyConfig{Enabled: true, ServerURL: "http://127.0.0.1:1", IdentityKeyFile: proposalKeyFile(t), Timeout: time.Second, Require: require})
		if err != nil {
			t.Fatalf("NewProposalVerifier: %v", err)
		}
		if v.Require() != require {
			t.Errorf("Require() = %v, want %v", v.Require(), require)
		}
	}
}
