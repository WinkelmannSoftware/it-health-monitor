package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func serverDefaultPolicy() ManagedPolicy {
	return ManagedPolicy{
		SchemaVersion:  policySchemaVersion,
		Heartbeat:      PolicyInterval{300},
		MiniHealth:     PolicyMiniHealth{true, 300, []string{"cpu_percent", "ram_percent", "cpu_temperature_c", "filesystem_used_percent", "disk_temperature_c", "load_1m"}},
		DetailedHealth: PolicyInterval{43200}, DiskSMART: PolicyInterval{7200}, Inventory: PolicyInterval{86400},
		ImmediateEvents: PolicyToggle{true}, JitterSeconds: 30,
		MaintenanceMode: PolicyMode{true, 60, 600, 7200}, DiagnosticMode: PolicyMode{false, 60, 600, 7200},
	}
}

func validPolicyDownload(t *testing.T, version int64) PolicyDownload {
	t.Helper()
	p := serverDefaultPolicy()
	hash, err := hashManagedPolicy(p)
	if err != nil {
		t.Fatal(err)
	}
	return PolicyDownload{SchemaVersion: "1.0", PolicyVersion: version, PolicyHash: hash, GeneratedAt: time.Now().UTC(), NextCheckSeconds: 312, Policy: p}
}

func TestServerPolicyHashVector(t *testing.T) {
	hash, err := hashManagedPolicy(serverDefaultPolicy())
	if err != nil {
		t.Fatal(err)
	}
	const want = "sha256:32e663fe772f147541be1854fb287e7b118ca9cfbaff183fec33744be1b542ef"
	if hash != want {
		t.Fatalf("hash=%q want=%q", hash, want)
	}
}

func TestPolicyHintParsing(t *testing.T) {
	if hint, err := policyHintFromHeader(http.Header{}); err != nil || hint != nil {
		t.Fatalf("hint=%v err=%v", hint, err)
	}
	h := http.Header{}
	h.Set(desiredPolicyHeader, "2")
	h.Set(policyETagHeader, `"policy-2-test"`)
	hint, err := policyHintFromHeader(h)
	if err != nil || hint.DesiredVersion != 2 || hint.ETag == "" {
		t.Fatalf("hint=%#v err=%v", hint, err)
	}
	h.Del(policyETagHeader)
	if hint, err = policyHintFromHeader(h); err != nil || hint.ETag != "" {
		t.Fatalf("missing etag: %#v %v", hint, err)
	}
	for _, malformed := range []string{"abc", "0", "-1"} {
		h.Set(desiredPolicyHeader, malformed)
		if _, err := policyHintFromHeader(h); err == nil {
			t.Fatalf("accepted %q", malformed)
		}
	}
}

func TestPolicyEndpointDerivation(t *testing.T) {
	e, err := derivePolicyEndpoints("https://ws.example/api/v1/agent/messages")
	if err != nil || e.Download != "https://ws.example/api/v1/agent/policy" || e.Report != "https://ws.example/api/v1/agent/policy/report" {
		t.Fatalf("e=%#v err=%v", e, err)
	}
	for _, bad := range []string{"https://ws.example/messages", "https://ws.example/api/v1/agent/messages?x=1"} {
		if _, err := derivePolicyEndpoints(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestPolicyValidation(t *testing.T) {
	d := validPolicyDownload(t, 1)
	if err := validatePolicyDownload(d); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name   string
		mutate func(*PolicyDownload)
	}{
		{"hash", func(v *PolicyDownload) { v.PolicyHash = "sha256:bad" }},
		{"schema", func(v *PolicyDownload) { v.Policy.SchemaVersion = "2.0" }},
		{"interval", func(v *PolicyDownload) {
			v.Policy.DiskSMART.IntervalSeconds = 1
			v.PolicyHash, _ = hashManagedPolicy(v.Policy)
		}},
		{"metric", func(v *PolicyDownload) {
			v.Policy.MiniHealth.Metrics = []string{"unknown"}
			v.PolicyHash, _ = hashManagedPolicy(v.Policy)
		}},
		{"jitter", func(v *PolicyDownload) { v.Policy.JitterSeconds = 3601; v.PolicyHash, _ = hashManagedPolicy(v.Policy) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := d
			tt.mutate(&v)
			if validatePolicyDownload(v) == nil {
				t.Fatal("invalid policy accepted")
			}
		})
	}
	badJSON, _ := json.Marshal(d)
	badJSON = append(badJSON[:len(badJSON)-1], []byte(`,"unknown":true}`)...)
	if decodePolicyDownload(badJSON, &PolicyDownload{}) == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestAtomicActivationAndEffectiveConfig(t *testing.T) {
	stateDir := t.TempDir()
	paths := policyPathsFor(stateDir)
	local := defaultAgentConfig()
	local.TransportEndpoint = "https://local.example/api/v1/agent/messages"
	local.TransportTokenFile = "/secret/token"
	local.TransportBatchSize = 17
	if effective, source, err := effectiveAgentConfig(local, stateDir); err != nil || source != "lokale config.toml" || effective.SystemInterval != local.SystemInterval {
		t.Fatalf("fallback=%#v %q %v", effective, source, err)
	}
	first := validPolicyDownload(t, 1)
	raw, _ := json.Marshal(first)
	now := time.Now().UTC()
	if err := activatePolicy(paths, raw, first, `"policy-1-test"`, now); err != nil {
		t.Fatal(err)
	}
	effective, source, err := effectiveAgentConfig(local, stateDir)
	if err != nil || source != "WS.ITTC Policy v1" {
		t.Fatalf("source=%q err=%v", source, err)
	}
	if effective.SystemInterval != 300*time.Second || effective.DiskInterval != 7200*time.Second {
		t.Fatalf("effective=%#v", effective)
	}
	if effective.TransportEndpoint != local.TransportEndpoint || effective.TransportTokenFile != local.TransportTokenFile || effective.TransportBatchSize != 17 {
		t.Fatal("policy changed transport")
	}
	second := validPolicyDownload(t, 2)
	second.Policy.MiniHealth.IntervalSeconds = 600
	second.PolicyHash, _ = hashManagedPolicy(second.Policy)
	raw2, _ := json.Marshal(second)
	if err := activatePolicy(paths, raw2, second, `"policy-2-test"`, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var previous PolicyDownload
	previousRaw, err := os.ReadFile(paths.Previous)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(previousRaw, &previous); err != nil || previous.PolicyVersion != 1 {
		t.Fatalf("previous=%#v err=%v", previous, err)
	}
	state, err := loadPolicyState(paths)
	if err != nil || state.AppliedPolicyVersion != 2 {
		t.Fatalf("state=%#v err=%v", state, err)
	}
}

func TestInvalidPolicyDoesNotReplaceActive(t *testing.T) {
	stateDir := t.TempDir()
	paths := policyPathsFor(stateDir)
	d := validPolicyDownload(t, 1)
	raw, _ := json.Marshal(d)
	if err := activatePolicy(paths, raw, d, "etag", time.Now()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(paths.Active)
	invalid := validPolicyDownload(t, 2)
	invalid.PolicyHash = "bad"
	if validatePolicyDownload(invalid) == nil {
		t.Fatal("invalid accepted")
	}
	after, _ := os.ReadFile(paths.Active)
	if string(before) != string(after) {
		t.Fatal("active changed")
	}
}

func TestReconcileDownloadReportAndNoRedownload(t *testing.T) {
	d := validPolicyDownload(t, 1)
	raw, _ := json.Marshal(d)
	var downloads, reports atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/agent/policy", func(w http.ResponseWriter, r *http.Request) {
		downloads.Add(1)
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Error("missing auth")
		}
		w.Header().Set("ETag", `"policy-1-test"`)
		_, _ = w.Write(raw)
	})
	mux.HandleFunc("/api/v1/agent/policy/report", func(w http.ResponseWriter, r *http.Request) {
		reports.Add(1)
		var report PolicyReport
		_ = json.NewDecoder(r.Body).Decode(&report)
		if report.Status != "applied" || strings.Contains(string(mustJSON(report)), "token") {
			t.Errorf("report=%#v", report)
		}
		_, _ = w.Write([]byte(`{"status":"recorded"}`))
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	cfg := defaultAgentConfig()
	cfg.TransportEndpoint = s.URL + "/api/v1/agent/messages"
	stateDir := t.TempDir()
	client := s.Client()
	if err := reconcilePolicy(cfg, stateDir, "token", client, &PolicyHint{1, `"policy-1-test"`}); err != nil {
		t.Fatal(err)
	}
	if err := reconcilePolicy(cfg, stateDir, "token", client, &PolicyHint{1, `"policy-1-test"`}); err != nil {
		t.Fatal(err)
	}
	if downloads.Load() != 1 || reports.Load() != 1 {
		t.Fatalf("downloads=%d reports=%d", downloads.Load(), reports.Load())
	}
}

func TestReconcile304AndHTTPFailuresKeepActive(t *testing.T) {
	for _, code := range []int{http.StatusNotModified, http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			stateDir := t.TempDir()
			paths := policyPathsFor(stateDir)
			d := validPolicyDownload(t, 1)
			raw, _ := json.Marshal(d)
			if err := activatePolicy(paths, raw, d, "old", time.Now()); err != nil {
				t.Fatal(err)
			}
			before, _ := os.ReadFile(paths.Active)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("ETag", "old"); w.WriteHeader(code) }))
			defer s.Close()
			cfg := defaultAgentConfig()
			cfg.TransportEndpoint = s.URL + "/api/v1/agent/messages"
			err := reconcilePolicy(cfg, stateDir, "token", s.Client(), &PolicyHint{2, "new"})
			if code == http.StatusNotModified && err != nil {
				t.Fatal(err)
			}
			if code != http.StatusNotModified && err == nil {
				t.Fatal("expected error")
			}
			after, _ := os.ReadFile(paths.Active)
			if string(before) != string(after) {
				t.Fatal("active changed")
			}
		})
	}
}

func TestPendingReportRetry(t *testing.T) {
	d := validPolicyDownload(t, 1)
	raw, _ := json.Marshal(d)
	var fail atomic.Bool
	fail.Store(true)
	var reports atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/policy":
			w.Header().Set("ETag", "etag")
			_, _ = w.Write(raw)
		case "/api/v1/agent/policy/report":
			reports.Add(1)
			if fail.Load() {
				w.WriteHeader(500)
			} else {
				_, _ = w.Write([]byte(`{"status":"recorded"}`))
			}
		}
	}))
	defer s.Close()
	cfg := defaultAgentConfig()
	cfg.TransportEndpoint = s.URL + "/api/v1/agent/messages"
	stateDir := t.TempDir()
	if err := reconcilePolicy(cfg, stateDir, "token", s.Client(), &PolicyHint{1, "etag"}); err != nil {
		t.Fatal(err)
	}
	state, _ := loadPolicyState(policyPathsFor(stateDir))
	if state.PendingReport == nil {
		t.Fatal("pending report missing")
	}
	fail.Store(false)
	if err := reconcilePolicy(cfg, stateDir, "token", s.Client(), &PolicyHint{1, "etag"}); err != nil {
		t.Fatal(err)
	}
	state, _ = loadPolicyState(policyPathsFor(stateDir))
	if state.PendingReport != nil || reports.Load() != 2 {
		t.Fatalf("state=%#v reports=%d", state, reports.Load())
	}
}

func TestAtomicWriteFailureDoesNotCorruptExisting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("valid"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := atomicWrite(filepath.Join(path, "child"), []byte("bad"), 0640); err == nil {
		t.Fatal("expected write error")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "valid" {
		t.Fatalf("content=%q", raw)
	}
}

func TestDeterministicPolicyJitter(t *testing.T) {
	a := deterministicPolicyJitter("device", 1, "mini_health", 30)
	b := deterministicPolicyJitter("device", 1, "mini_health", 30)
	if a != b || a < 0 || a > 30*time.Second {
		t.Fatalf("a=%s b=%s", a, b)
	}
	if deterministicPolicyJitter("device", 1, "mini_health", 0) != 0 {
		t.Fatal("zero jitter")
	}
}

func mustJSON(v any) []byte {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

func TestRecordPolicyErrorIsBounded(t *testing.T) {
	paths := policyPathsFor(t.TempDir())
	err := recordPolicyError(paths, PolicyState{}, errors.New(strings.Repeat("x", 1000)))
	if err == nil {
		t.Fatal("cause expected")
	}
	state, _ := loadPolicyState(paths)
	if len(state.LastError) > 500 {
		t.Fatal("unbounded error")
	}
}

func TestSyncCollectsHintAndReconcilesOnce(t *testing.T) {
	d := validPolicyDownload(t, 3)
	raw, _ := json.Marshal(d)
	var downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/messages":
			w.Header().Set(desiredPolicyHeader, "3")
			w.Header().Set(policyETagHeader, `"policy-3-test"`)
			w.WriteHeader(http.StatusAccepted)
		case "/api/v1/agent/policy":
			downloads.Add(1)
			w.Header().Set("ETag", `"policy-3-test"`)
			_, _ = w.Write(raw)
		case "/api/v1/agent/policy/report":
			_, _ = w.Write([]byte(`{"status":"recorded"}`))
		}
	}))
	defer server.Close()
	outbox := t.TempDir()
	for i := 0; i < 2; i++ {
		payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "system_measurement", MessageID: "msg_" + string(rune('a'+i)), CollectedAt: time.Now().Add(time.Duration(i) * time.Second)}
		if _, err := enqueuePayload(outbox, payload); err != nil {
			t.Fatal(err)
		}
	}
	tokenFile := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenFile, []byte("device-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := defaultAgentConfig()
	cfg.TransportEnabled = true
	cfg.TransportEndpoint = server.URL + "/api/v1/agent/messages"
	cfg.TransportTokenFile = tokenFile
	result, err := syncOutboxWithPolicy(cfg, outbox, t.TempDir())
	if err != nil || result.Sent != 2 || result.PolicyHint == nil || downloads.Load() != 1 {
		t.Fatalf("result=%#v downloads=%d err=%v", result, downloads.Load(), err)
	}
}

func TestSyncMissingOrMalformedHintDoesNotDownload(t *testing.T) {
	for _, value := range []string{"", "malformed"} {
		t.Run(value, func(t *testing.T) {
			var downloads atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/v1/agent/messages" {
					if value != "" {
						w.Header().Set(desiredPolicyHeader, value)
					}
					w.WriteHeader(http.StatusAccepted)
					return
				}
				downloads.Add(1)
			}))
			defer server.Close()
			outbox := t.TempDir()
			payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "inventory", MessageID: "msg_test", CollectedAt: time.Now()}
			_, _ = enqueuePayload(outbox, payload)
			tokenFile := filepath.Join(t.TempDir(), "token")
			_ = os.WriteFile(tokenFile, []byte("legacy-or-device"), 0600)
			cfg := defaultAgentConfig()
			cfg.TransportEnabled = true
			cfg.TransportEndpoint = server.URL + "/api/v1/agent/messages"
			cfg.TransportTokenFile = tokenFile
			result, err := syncOutboxWithPolicy(cfg, outbox, t.TempDir())
			if err != nil || result.Sent != 1 || downloads.Load() != 0 {
				t.Fatalf("result=%#v downloads=%d err=%v", result, downloads.Load(), err)
			}
		})
	}
}

func TestPolicyDownloadTimeoutKeepsActive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(40 * time.Millisecond) }))
	defer server.Close()
	stateDir := t.TempDir()
	paths := policyPathsFor(stateDir)
	d := validPolicyDownload(t, 1)
	raw, _ := json.Marshal(d)
	if err := activatePolicy(paths, raw, d, "old", time.Now()); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(paths.Active)
	cfg := defaultAgentConfig()
	cfg.TransportEndpoint = server.URL + "/api/v1/agent/messages"
	client := server.Client()
	client.Timeout = 5 * time.Millisecond
	if err := reconcilePolicy(cfg, stateDir, "token", client, &PolicyHint{2, "new"}); err == nil {
		t.Fatal("timeout expected")
	}
	after, _ := os.ReadFile(paths.Active)
	if string(before) != string(after) {
		t.Fatal("active changed")
	}
}

func TestInvalidJSONAndHashAreRejected(t *testing.T) {
	for _, name := range []string{"json", "hash"} {
		t.Run(name, func(t *testing.T) {
			var status string
			d := validPolicyDownload(t, 2)
			var raw []byte
			if name == "json" {
				raw = []byte(`{"schema_version":"1.0","policy_version":2,"policy_hash":"sha256:invalid","generated_at":"2026-08-24T00:00:00Z","next_check_seconds":300,"policy":"invalid"}`)
			} else {
				d.PolicyHash = "sha256:invalid"
				raw, _ = json.Marshal(d)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/report") {
					var report PolicyReport
					_ = json.NewDecoder(r.Body).Decode(&report)
					status = report.Status
					_, _ = w.Write([]byte(`{"status":"recorded"}`))
					return
				}
				_, _ = w.Write(raw)
			}))
			defer server.Close()
			cfg := defaultAgentConfig()
			cfg.TransportEndpoint = server.URL + "/api/v1/agent/messages"
			err := reconcilePolicy(cfg, t.TempDir(), "token", server.Client(), &PolicyHint{2, "etag"})
			if err == nil || status != "rejected" {
				t.Fatalf("status=%q err=%v", status, err)
			}
		})
	}
}

func TestAllPolicyReportStatusesAndNoToken(t *testing.T) {
	var bodies [][]byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	for _, status := range []string{"applied", "rejected", "error"} {
		if err := sendPolicyReport(server.Client(), server.URL, "top-secret-token", newPolicyReport(1, "sha256:test", status, errors.New("short error"))); err != nil {
			t.Fatal(err)
		}
	}
	for _, body := range bodies {
		if strings.Contains(string(body), "top-secret-token") {
			t.Fatal("token leaked")
		}
	}
}
