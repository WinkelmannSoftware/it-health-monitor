package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func transportTableCount(contents string) int {
	count := 0
	for _, line := range strings.Split(strings.ReplaceAll(contents, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "[transport]" || strings.HasPrefix(line, "[transport] #") {
			count++
		}
	}
	return count
}

func ensureTransportConfig(t *testing.T, initial string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "scripts/ensure-transport-config.sh", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ensure transport config: %v\n%s", err, output)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func TestNewInstallTemplateHasExactlyOneTransportTable(t *testing.T) {
	contents, err := os.ReadFile("config.toml")
	if err != nil {
		t.Fatal(err)
	}
	if got := transportTableCount(string(contents)); got != 1 {
		t.Fatalf("transport tables in installation template = %d, want 1", got)
	}
}

func TestUpgradePreservesExistingTransportConfig(t *testing.T) {
	initial := `[intervals]
system = "5m"

[transport] # existing production values
enabled = true
endpoint = "https://monitor.example/api/v1/agent/messages"
token_file = "/secure/device.token"
timeout = "47s"
batch_size = 73
`
	got := ensureTransportConfig(t, initial)
	if got != initial {
		t.Fatalf("existing config changed during upgrade\n--- got ---\n%s\n--- want ---\n%s", got, initial)
	}
	if count := transportTableCount(got); count != 1 {
		t.Fatalf("transport tables after upgrade = %d, want 1", count)
	}
	for _, value := range []string{
		`endpoint = "https://monitor.example/api/v1/agent/messages"`,
		`token_file = "/secure/device.token"`,
		`timeout = "47s"`,
		`batch_size = 73`,
	} {
		if !strings.Contains(got, value) {
			t.Errorf("existing transport value not preserved: %s", value)
		}
	}
}

func TestUpgradeAddsMissingTransportConfigOnce(t *testing.T) {
	initial := "[intervals]\nsystem = \"5m\"\n"
	got := ensureTransportConfig(t, initial)
	got = ensureTransportConfig(t, got)
	if count := transportTableCount(got); count != 1 {
		t.Fatalf("transport tables after repeated upgrade = %d, want 1", count)
	}
	for _, defaultValue := range []string{
		`enabled = false`,
		`endpoint = ""`,
		`token_file = "/etc/wsittc-agent/agent.token"`,
		`timeout = "15s"`,
		`batch_size = 20`,
	} {
		if !strings.Contains(got, defaultValue) {
			t.Errorf("missing transport default: %s", defaultValue)
		}
	}
}

func TestUpgradeRecognizesCRLFTransportTable(t *testing.T) {
	initial := "[transport]\r\nenabled = true\r\nendpoint = \"https://example.test/api/v1/agent/messages\"\r\n"
	got := ensureTransportConfig(t, initial)
	if got != initial || transportTableCount(got) != 1 {
		t.Fatalf("CRLF transport config was changed: %q", got)
	}
}
