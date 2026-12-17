// HYDRA-UMC-JOB-DISPATCHER - src/dispatcher/mqttstate_loop_test.go
// Copyright (C) 2026 JuanenRac (Electro Hobby 3D) <electrohobby3d@gmail.com>
// GPL-3.0-or-later - see LICENSE
package dispatcher

import (
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStatePublisher_TheLoopPublishesAndStopsTwiceWithoutHarm(t *testing.T) {
	cfg := MissionStateConfig{Enabled: true, URL: "mqtt://127.0.0.1:1883", Topic: "plant/queue", Interval: time.Second, Refresh: time.Hour}
	p, err := NewStatePublisher(NewEngine(), cfg, func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	p.cfg.Interval = 5 * time.Millisecond
	var mu sync.Mutex
	published := 0
	p.publish = func(MissionStateConfig, []byte) error {
		mu.Lock()
		defer mu.Unlock()
		published++
		return nil
	}
	p.Start()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := published
		mu.Unlock()
		if n >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the loop never published")
		}
		time.Sleep(5 * time.Millisecond)
	}
	p.Stop()
	p.Stop()
	mu.Lock()
	defer mu.Unlock()
	if published != 1 {
		t.Fatalf("an unchanged state with a long refresh must be published once, got %d", published)
	}
}

func TestNewStatePublisher_RefusesASettingThatCannotBeUsed(t *testing.T) {
	if _, err := NewStatePublisher(NewEngine(), MissionStateConfig{Enabled: true, URL: "http://x", Topic: "t"}, nil); err == nil {
		t.Fatal("a setting with a bad URL was accepted")
	}
}

// fakeBroker answers the CONNECT with the given code and keeps what the client sent after it.
func fakeBroker(t *testing.T, code byte) (string, <-chan []byte) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan []byte, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			got <- nil
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		connect := make([]byte, 256)
		if _, err := conn.Read(connect); err != nil {
			got <- nil
			return
		}
		if _, err := conn.Write([]byte{0x20, 0x02, 0x00, code}); err != nil {
			got <- nil
			return
		}
		rest, _ := io.ReadAll(conn)
		got <- rest
	}()
	return "mqtt://" + ln.Addr().String(), got
}

func TestPublishOnce_SendsAConnectAPublishAndADisconnect(t *testing.T) {
	url, got := fakeBroker(t, 0)
	err := publishOnce(MissionStateConfig{URL: url, Topic: "plant/queue", User: "operator", Password: "x"}, []byte(`{"jobs":0}`))
	if err != nil {
		t.Fatalf("publishOnce: %v", err)
	}
	sent := <-got
	if len(sent) == 0 || sent[0] != 0x31 || !strings.Contains(string(sent), "plant/queue") || !strings.Contains(string(sent), `{"jobs":0}`) {
		t.Fatalf("the broker received %q", sent)
	}
	if sent[len(sent)-2] != 0xe0 {
		t.Fatalf("the connection was not closed with a DISCONNECT: %q", sent)
	}
}

func TestPublishOnce_ABrokerThatRefusesIsAnError(t *testing.T) {
	url, _ := fakeBroker(t, 5)
	err := publishOnce(MissionStateConfig{URL: url, Topic: "t"}, []byte("{}"))
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("a refused connection = %v", err)
	}
}

func TestPublishOnce_BadAddressesAreErrors(t *testing.T) {
	if err := publishOnce(MissionStateConfig{URL: "mqtt://[::1", Topic: "t"}, nil); err == nil {
		t.Error("an address that does not parse was accepted")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	ln.Close()
	if err := publishOnce(MissionStateConfig{URL: "mqtt://" + address, Topic: "t"}, nil); err == nil {
		t.Error("a port nobody listens on was reached")
	}
}
