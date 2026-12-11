// =============================================================================
// HYDRA-UMC-JOB-DISPATCHER - hostguard_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
// =============================================================================

package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func askGuard(address string, hasCredential bool, host, origin string) int {
	served := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Host = host
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	answer := httptest.NewRecorder()
	guardHost(served, address, hasCredential).ServeHTTP(answer, request)
	return answer.Code
}

func TestAnOpenLoopbackServiceOnlyAnswersToTheNamesOfThisMachine(t *testing.T) {
	for _, host := range []string{"localhost", "LocalHost:80", "localhost.", "127.0.0.1:9", "[::1]:9", ""} {
		if code := askGuard("127.0.0.1:1", false, host, ""); code != http.StatusOK {
			t.Errorf("host %q: %d", host, code)
		}
	}
	for _, host := range []string{"evil.example", "localhost.evil.example", "10.0.0.5:80", "::1", "user@localhost"} {
		if code := askGuard("localhost:1", false, host, ""); code != http.StatusMisdirectedRequest {
			t.Errorf("host %q: %d", host, code)
		}
	}
	for _, origin := range []string{"http://evil.example", "null"} {
		if code := askGuard("[::1]:1", false, "localhost", origin); code != http.StatusMisdirectedRequest {
			t.Errorf("origin %q: %d", origin, code)
		}
	}
	if code := askGuard("127.0.0.1:1", false, "localhost", "http://localhost:3000"); code != http.StatusOK {
		t.Errorf("own origin: %d", code)
	}
}

func TestAListedNameACredentialAndAnotherAddressAreNotRefused(t *testing.T) {
	t.Setenv(allowedHostsEnv, "cell.local, other")
	if askGuard("127.0.0.1:1", false, "cell.local:80", "") != http.StatusOK {
		t.Error("a listed name was refused")
	}
	if askGuard("127.0.0.1:1", true, "evil.example", "") != http.StatusOK {
		t.Error("a service with a credential was guarded")
	}
	for _, address := range []string{"0.0.0.0:1", ":1", "192.0.2.1:1"} {
		if askGuard(address, false, "evil.example", "") != http.StatusOK {
			t.Errorf("%s was guarded", address)
		}
	}
}
