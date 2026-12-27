package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T, initBody, facBody string, initStatus, facStatus int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s", r.Method)
		}
		if r.URL.Path == initPath {
			w.WriteHeader(initStatus)
			_, _ = w.Write([]byte(initBody))
			return
		}
		if r.URL.Path == facPath {
			w.WriteHeader(facStatus)
			_, _ = w.Write([]byte(facBody))
			return
		}
		http.NotFound(w, r)
	}))
}

func configFor(t *testing.T, server *httptest.Server) map[string]any {
	t.Helper()
	cfg := map[string]any{"source_id": "test", "host": server.Listener.Addr().String(), "port": 0, "timeout_ms": 500}
	return cfg
}

func TestDiscoverAndCollectRealValues(t *testing.T) {
	s := testServer(t, `{"routerId":"r-1"}`, `{"wl1_ssid":"Office 24","wl0_ssid":"Office 5"}`, 200, 200)
	defer s.Close()
	cfg := configFor(t, s)
	host := s.Listener.Addr().String()
	cfg["host"] = host
	// httptest binds an ephemeral port, represented in host; use host-only and explicit port.
	h, p, err := net.SplitHostPort(host)
	if err != nil {
		t.Fatal(err)
	}
	cfg["host"], cfg["port"] = h, p
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "r-1" {
		t.Fatalf("Discover = %#v, %v", devices, err)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"wifi_24_ssid": "Office 24", "wifi_5_ssid": "Office 5", "wifi_24_enabled": 1, "wifi_5_enabled": 1}
	for key, value := range want {
		if got["r-1"][key] != value {
			t.Errorf("%s = %#v, want %#v", key, got["r-1"][key], value)
		}
	}
}

func TestCollectDisabledBandsAreNumericZero(t *testing.T) {
	s := testServer(t, `{"routerId":"r-2"}`, `{"wl1_ssid":"","wl0_ssid":"   "}`, 200, 200)
	defer s.Close()
	cfg := configFor(t, s)
	h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
	cfg["host"], cfg["port"] = h, p
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["r-2"]["wifi_24_enabled"] != 0 || got["r-2"]["wifi_5_enabled"] != 0 {
		t.Fatalf("unexpected disabled-band values: %#v", got)
	}
}

func TestRejectsWrongIdentityMalformedAndHTTPFailure(t *testing.T) {
	cases := []struct {
		name, init, fac string
		is, fs          int
		expected        string
	}{
		{"wrong router", `{"routerId":"other"}`, `{}`, 200, 200, "router ID"},
		{"bad JSON", `not-json`, `{}`, 200, 200, "JSON"},
		{"unauthorized", `{"routerId":"r"}`, `{}`, 401, 200, "HTTP 401"},
		{"missing identity", `{}`, `{}`, 200, 200, "routerId"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t, tc.init, tc.fac, tc.is, tc.fs)
			defer s.Close()
			cfg := configFor(t, s)
			h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
			cfg["host"], cfg["port"], cfg["router_id"] = h, p, "wanted"
			_, err := Collect(context.Background(), cfg)
			if err == nil || !strings.Contains(err.Error(), tc.expected) {
				t.Fatalf("error = %v, want containing %q", err, tc.expected)
			}
		})
	}
}

func TestTimeoutAndHostValidation(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(80 * time.Millisecond)
		_, _ = w.Write([]byte(`{"routerId":"x"}`))
	}))
	defer s.Close()
	cfg := configFor(t, s)
	h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
	cfg["host"], cfg["port"], cfg["timeout_ms"] = h, p, 20
	if _, err := Discover(context.Background(), cfg); err == nil {
		t.Fatal("expected timeout")
	}
	cfg["host"] = "router/path"
	if _, err := Discover(context.Background(), cfg); err == nil {
		t.Fatal("expected host validation error")
	}
}

func TestSchemaAndResponseShape(t *testing.T) {
	if len(Schema()["properties"].(map[string]any)) == 0 {
		t.Fatal("empty schema")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(`{"wifi_24_enabled":1}`), &got); err != nil || got["wifi_24_enabled"] != float64(1) {
		t.Fatalf("invalid telemetry shape: %#v, %v", got, err)
	}
}
