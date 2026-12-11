// =============================================================================
// HYDRA-UMC-JOB-DISPATCHER - hostguard.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
// =============================================================================

package main

// Refuse a request that reached an open service on loopback under somebody else's name.
//
// A service that listens on loopback with no token trusts that only this machine calls it. A browser on this machine breaks that: any web page
// can point its own domain at 127.0.0.1 (DNS rebinding) and then read and post to the service as if it were part of that site. The browser
// still says which name it asked for, in the Host header, and where the page came from, in Origin. So, while no credential is configured and
// the service listens on loopback, a request is served only when those headers name this machine (localhost, a loopback address, or a name
// listed in the environment variable HYDRA_UMC_JOB_DISPATCHER_ALLOWED_HOSTS, comma separated); anything else gets 421. A service with a token, or one that listens on
// another address, is not affected.

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

const allowedHostsEnv = "HYDRA_UMC_JOB_DISPATCHER_ALLOWED_HOSTS"

// hostName is the name of a Host header or of the authority of an origin, without the port and the brackets, in lower case ("" when unreadable).
func hostName(authority string) string {
	parsed, err := url.Parse("//" + strings.TrimSpace(authority))
	if err != nil || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return ""
	}
	if !strings.HasPrefix(parsed.Host, "[") && strings.Count(parsed.Host, ":") > 1 {
		return ""
	}
	return strings.ToLower(strings.TrimRight(parsed.Hostname(), "."))
}

func isLoopbackName(name string) bool {
	ip := net.ParseIP(name)
	return name == "localhost" || (ip != nil && ip.IsLoopback())
}

// foreignHeader is "Host" or "Origin" when that header names something other than this machine, and "" when both are fine.
func foreignHeader(r *http.Request, allowed string) string {
	listed := map[string]bool{}
	for _, item := range strings.Split(allowed, ",") {
		if name := hostName(item); name != "" {
			listed[name] = true
		}
	}
	ours := func(name string) bool { return name != "" && (isLoopbackName(name) || listed[name]) }
	// an HTTP/1.0 request may have no Host: no browser sends one
	if r.Host != "" && !ours(hostName(r.Host)) {
		return "Host"
	}
	for _, origin := range r.Header.Values("Origin") {
		parsed, err := url.Parse(strings.TrimSpace(origin))
		if err != nil || !ours(hostName(parsed.Host)) {
			return "Origin"
		}
	}
	return ""
}

// guardHost wraps next with the check when the service listens on loopback (address) and asks callers for no credential.
func guardHost(next http.Handler, address string, hasCredential bool) http.Handler {
	host, _, err := net.SplitHostPort(address)
	if hasCredential || err != nil || !isLoopbackName(strings.ToLower(host)) {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := foreignHeader(r, os.Getenv(allowedHostsEnv))
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusMisdirectedRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "the " + header + " header does not name this machine (see " + allowedHostsEnv + ")"})
	})
}
