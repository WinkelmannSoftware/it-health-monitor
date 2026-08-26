package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"time"
)

const policySchemaVersion = "1.0"
const maxPolicyInterval = 365 * 24 * 60 * 60

type PolicyInterval struct {
	IntervalSeconds int `json:"interval_seconds"`
}
type PolicyToggle struct {
	Enabled bool `json:"enabled"`
}
type PolicyMiniHealth struct {
	Enabled         bool     `json:"enabled"`
	IntervalSeconds int      `json:"interval_seconds"`
	Metrics         []string `json:"metrics"`
}
type PolicyMode struct {
	Enabled               bool `json:"enabled"`
	SystemIntervalSeconds int  `json:"system_interval_seconds"`
	DiskIntervalSeconds   int  `json:"disk_interval_seconds"`
	MaxDurationSeconds    int  `json:"max_duration_seconds"`
}
type ManagedPolicy struct {
	SchemaVersion   string           `json:"schema_version"`
	Heartbeat       PolicyInterval   `json:"heartbeat"`
	MiniHealth      PolicyMiniHealth `json:"mini_health"`
	DetailedHealth  PolicyInterval   `json:"detailed_health"`
	DiskSMART       PolicyInterval   `json:"disk_smart"`
	Inventory       PolicyInterval   `json:"inventory"`
	ImmediateEvents PolicyToggle     `json:"immediate_events"`
	JitterSeconds   int              `json:"jitter_seconds"`
	MaintenanceMode PolicyMode       `json:"maintenance_mode"`
	DiagnosticMode  PolicyMode       `json:"diagnostic_mode"`
}
type PolicyDownload struct {
	SchemaVersion    string        `json:"schema_version"`
	PolicyVersion    int64         `json:"policy_version"`
	PolicyHash       string        `json:"policy_hash"`
	GeneratedAt      time.Time     `json:"generated_at"`
	NextCheckSeconds int           `json:"next_check_seconds"`
	Policy           ManagedPolicy `json:"policy"`
}

func decodePolicyDownload(raw []byte, out *PolicyDownload) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return fmt.Errorf("Policy JSON: %w", err)
	}
	if decoder.Decode(&struct{}{}) == nil {
		return fmt.Errorf("Policy JSON enthält mehrere Werte")
	}
	return nil
}

func hashManagedPolicy(value ManagedPolicy) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func validatePolicyDownload(d PolicyDownload) error {
	if d.SchemaVersion != policySchemaVersion || d.Policy.SchemaVersion != policySchemaVersion || d.SchemaVersion != d.Policy.SchemaVersion {
		return fmt.Errorf("unbekannte Policy-Schema-Version")
	}
	if d.PolicyVersion <= 0 {
		return fmt.Errorf("policy_version muss positiv sein")
	}
	hash, err := hashManagedPolicy(d.Policy)
	if err != nil || hash != d.PolicyHash {
		return fmt.Errorf("Policy SHA-256 stimmt nicht überein")
	}
	return validateManagedPolicy(d.Policy)
}

func validateManagedPolicy(p ManagedPolicy) error {
	for name, value := range map[string]int{"heartbeat": p.Heartbeat.IntervalSeconds, "mini_health": p.MiniHealth.IntervalSeconds, "detailed_health": p.DetailedHealth.IntervalSeconds, "disk_smart": p.DiskSMART.IntervalSeconds, "inventory": p.Inventory.IntervalSeconds} {
		if value < 30 || value > maxPolicyInterval {
			return fmt.Errorf("%s.interval_seconds muss zwischen 30 und %d liegen", name, maxPolicyInterval)
		}
	}
	if p.JitterSeconds < 0 || p.JitterSeconds > 3600 {
		return fmt.Errorf("jitter_seconds muss zwischen 0 und 3600 liegen")
	}
	known := map[string]bool{"cpu_percent": true, "ram_percent": true, "cpu_temperature_c": true, "filesystem_used_percent": true, "disk_temperature_c": true, "load_1m": true}
	if len(p.MiniHealth.Metrics) == 0 {
		return fmt.Errorf("mini_health benötigt mindestens eine Metrik")
	}
	seen := map[string]bool{}
	for _, m := range p.MiniHealth.Metrics {
		if !known[m] {
			return fmt.Errorf("unbekannte Metrik %q", m)
		}
		if seen[m] {
			return fmt.Errorf("Metrik %q ist doppelt", m)
		}
		seen[m] = true
	}
	for name, mode := range map[string]PolicyMode{"maintenance_mode": p.MaintenanceMode, "diagnostic_mode": p.DiagnosticMode} {
		if mode.SystemIntervalSeconds < 30 || mode.SystemIntervalSeconds > maxPolicyInterval || mode.DiskIntervalSeconds < 30 || mode.DiskIntervalSeconds > maxPolicyInterval || mode.MaxDurationSeconds <= 0 || mode.MaxDurationSeconds > maxPolicyInterval {
			return fmt.Errorf("%s enthält ungültige Intervalle", name)
		}
	}
	return nil
}

func loadActivePolicy(stateDir string) (PolicyDownload, error) {
	var d PolicyDownload
	raw, err := os.ReadFile(policyPathsFor(stateDir).Active)
	if err != nil {
		return d, err
	}
	if err := decodePolicyDownload(raw, &d); err != nil {
		return d, err
	}
	if err := validatePolicyDownload(d); err != nil {
		return d, err
	}
	return d, nil
}

func effectiveAgentConfig(local AgentConfig, stateDir string) (AgentConfig, string, error) {
	d, err := loadActivePolicy(stateDir)
	if err != nil {
		if os.IsNotExist(err) {
			return local, "lokale config.toml", nil
		}
		return local, "lokale config.toml", err
	}
	effective := local
	effective.SystemInterval = time.Duration(d.Policy.MiniHealth.IntervalSeconds) * time.Second
	effective.DiskInterval = time.Duration(d.Policy.DiskSMART.IntervalSeconds) * time.Second
	effective.MaintenanceSystemInterval = time.Duration(d.Policy.MaintenanceMode.SystemIntervalSeconds) * time.Second
	effective.MaintenanceDiskInterval = time.Duration(d.Policy.MaintenanceMode.DiskIntervalSeconds) * time.Second
	effective.MaintenanceDefaultDuration = time.Duration(d.Policy.MaintenanceMode.MaxDurationSeconds) * time.Second
	return effective, fmt.Sprintf("WS.ITTC Policy v%d", d.PolicyVersion), nil
}

func deterministicPolicyJitter(deviceID string, policyVersion int64, measurementType string, maxSeconds int) time.Duration {
	if maxSeconds <= 0 {
		return 0
	}
	h := fnv.New32a()
	_, _ = fmt.Fprintf(h, "%s\x1f%d\x1f%s", deviceID, policyVersion, measurementType)
	return time.Duration(h.Sum32()%uint32(maxSeconds+1)) * time.Second
}
