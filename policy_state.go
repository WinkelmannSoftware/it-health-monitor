package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type PolicyState struct {
	SchemaVersion        string        `json:"schema_version,omitempty"`
	DesiredPolicyVersion int64         `json:"desired_policy_version,omitempty"`
	AppliedPolicyVersion int64         `json:"applied_policy_version,omitempty"`
	PolicyHash           string        `json:"policy_hash,omitempty"`
	PolicyETag           string        `json:"policy_etag,omitempty"`
	DownloadedAt         *time.Time    `json:"downloaded_at,omitempty"`
	AppliedAt            *time.Time    `json:"applied_at,omitempty"`
	LastCheckAt          *time.Time    `json:"last_check_at,omitempty"`
	LastError            string        `json:"last_error,omitempty"`
	LastErrorAt          *time.Time    `json:"last_error_at,omitempty"`
	NextCheckSeconds     int           `json:"next_check_seconds,omitempty"`
	PendingReport        *PolicyReport `json:"pending_report,omitempty"`
}

type PolicyReport struct {
	PolicyVersion int64     `json:"policy_version"`
	PolicyHash    string    `json:"policy_hash"`
	Status        string    `json:"status"`
	ReportedAt    time.Time `json:"reported_at"`
	Error         string    `json:"error"`
}

type policyPaths struct{ Dir, Active, Previous, State string }

func policyPathsFor(stateDir string) policyPaths {
	dir := filepath.Join(stateDir, "policy")
	return policyPaths{dir, filepath.Join(dir, "active.json"), filepath.Join(dir, "previous.json"), filepath.Join(dir, "state.json")}
}

func loadPolicyState(paths policyPaths) (PolicyState, error) {
	var state PolicyState
	raw, err := os.ReadFile(paths.State)
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		return state, fmt.Errorf("Policy-State lesen: %w", err)
	}
	return state, nil
}

func atomicWrite(path string, raw []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".policy-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err = tmp.Chmod(perm); err == nil {
		_, err = tmp.Write(raw)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func savePolicyState(paths policyPaths, state PolicyState) error {
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(paths.State, append(raw, '\n'), 0640)
}

func activatePolicy(paths policyPaths, raw []byte, download PolicyDownload, etag string, now time.Time) error {
	if err := os.MkdirAll(paths.Dir, 0750); err != nil {
		return err
	}
	staged := filepath.Join(paths.Dir, ".active-staged.json")
	if err := atomicWrite(staged, append(raw, '\n'), 0640); err != nil {
		return err
	}
	defer os.Remove(staged)
	if _, err := os.Stat(paths.Active); err == nil {
		old, readErr := os.ReadFile(paths.Active)
		if readErr != nil {
			return readErr
		}
		if err := atomicWrite(paths.Previous, old, 0640); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(staged, paths.Active); err != nil {
		return err
	}
	state := PolicyState{SchemaVersion: download.SchemaVersion, DesiredPolicyVersion: download.PolicyVersion, AppliedPolicyVersion: download.PolicyVersion, PolicyHash: download.PolicyHash, PolicyETag: etag, DownloadedAt: &now, AppliedAt: &now, LastCheckAt: &now, NextCheckSeconds: download.NextCheckSeconds}
	return savePolicyState(paths, state)
}

func recordPolicyError(paths policyPaths, state PolicyState, cause error) error {
	now := time.Now().UTC()
	state.LastError = limitedPolicyError(cause)
	state.LastErrorAt = &now
	if err := savePolicyState(paths, state); err != nil {
		return fmt.Errorf("%s; Policy-State speichern: %w", state.LastError, err)
	}
	return cause
}

func limitedPolicyError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len(message) > 500 {
		message = message[:500]
	}
	return message
}

func printPolicyStatus(stateDir string) {
	paths := policyPathsFor(stateDir)
	state, stateErr := loadPolicyState(paths)
	download, policyErr := loadActivePolicy(stateDir)
	fmt.Println("WS.ITTC Agent Policy")
	fmt.Println()
	if policyErr != nil {
		fmt.Println("Keine zentrale Policy empfangen.")
		fmt.Println("Lokale Konfiguration aktiv.")
		if stateErr == nil && state.LastError != "" {
			fmt.Printf("Letzter Policy-Fehler: %s\n", state.LastError)
		}
		return
	}
	fmt.Println("Quelle:")
	fmt.Println("Managed Policy")
	fmt.Printf("\nSchema:\n%s\n", download.SchemaVersion)
	if state.DesiredPolicyVersion > 0 {
		fmt.Printf("\nGewünscht:\nVersion %d\n", state.DesiredPolicyVersion)
	}
	fmt.Printf("\nAngewendet:\nVersion %d\n", download.PolicyVersion)
	fmt.Printf("\nHash:\n%s\n", download.PolicyHash)
	if state.PolicyETag != "" {
		fmt.Printf("\nETag:\n%s\n", state.PolicyETag)
	}
	if state.LastCheckAt != nil {
		fmt.Printf("\nLetzte Prüfung:\n%s\n", state.LastCheckAt.Local().Format(time.RFC3339))
	}
	if state.AppliedAt != nil {
		fmt.Printf("\nLetzte Anwendung:\n%s\n", state.AppliedAt.Local().Format(time.RFC3339))
	}
	status := "Aktuell"
	if state.PendingReport != nil {
		status = "Aktiv; Report ausstehend"
	} else if state.LastError != "" {
		status = "Aktiv; letzter Abgleich fehlerhaft"
	} else if state.DesiredPolicyVersion != 0 && state.DesiredPolicyVersion != state.AppliedPolicyVersion {
		status = "Aktualisierung ausstehend"
	}
	fmt.Printf("\nStatus:\n%s\n", status)
}
