package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	desiredPolicyHeader = "X-WSITTC-Desired-Policy-Version"
	policyETagHeader    = "X-WSITTC-Policy-ETag"
)

type PolicyHint struct {
	DesiredVersion int64
	ETag           string
}

type policyEndpoints struct {
	Download string
	Report   string
}

func derivePolicyEndpoints(ingestion string) (policyEndpoints, error) {
	u, err := url.Parse(ingestion)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return policyEndpoints{}, errors.New("Transport-Endpunkt ist keine gültige URL")
	}
	if u.RawQuery != "" || u.Fragment != "" || strings.TrimSuffix(u.Path, "/") != "/api/v1/agent/messages" {
		return policyEndpoints{}, errors.New("Transport-Endpunkt entspricht nicht /api/v1/agent/messages")
	}
	localHTTP := u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
	if u.Scheme != "https" && !localHTTP {
		return policyEndpoints{}, errors.New("Policy Control erfordert HTTPS; HTTP ist nur für localhost erlaubt")
	}
	base := *u
	base.RawQuery, base.Fragment = "", ""
	base.Path = "/api/v1/agent/policy"
	download := base.String()
	base.Path = "/api/v1/agent/policy/report"
	return policyEndpoints{Download: download, Report: base.String()}, nil
}

func policyHintFromHeader(h http.Header) (*PolicyHint, error) {
	raw := strings.TrimSpace(h.Get(desiredPolicyHeader))
	if raw == "" {
		return nil, nil
	}
	version, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || version <= 0 {
		return nil, fmt.Errorf("ungültiger %s Header", desiredPolicyHeader)
	}
	return &PolicyHint{DesiredVersion: version, ETag: strings.TrimSpace(h.Get(policyETagHeader))}, nil
}

func mergePolicyHint(current, next *PolicyHint) *PolicyHint {
	if next == nil {
		return current
	}
	if current == nil || next.DesiredVersion > current.DesiredVersion || next.DesiredVersion == current.DesiredVersion && next.ETag != "" {
		copy := *next
		return &copy
	}
	return current
}

func reconcilePolicy(cfg AgentConfig, stateDir, token string, client *http.Client, hint *PolicyHint) error {
	if hint == nil {
		return nil
	}
	paths := policyPathsFor(stateDir)
	state, _ := loadPolicyState(paths)
	now := time.Now().UTC()
	state.DesiredPolicyVersion = hint.DesiredVersion
	state.LastCheckAt = &now
	endpoints, err := derivePolicyEndpoints(cfg.TransportEndpoint)
	if err != nil {
		return recordPolicyError(paths, state, err)
	}
	if state.PendingReport != nil {
		if err := sendPolicyReport(client, endpoints.Report, token, *state.PendingReport); err == nil {
			state.PendingReport = nil
			state.LastError = ""
			state.LastErrorAt = nil
			if err := savePolicyState(paths, state); err != nil {
				return err
			}
		}
	}
	if state.AppliedPolicyVersion == hint.DesiredVersion && (hint.ETag == "" || state.PolicyETag == hint.ETag) {
		return savePolicyState(paths, state)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, endpoints.Download, nil)
	if err != nil {
		return recordPolicyError(paths, state, err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "wsittc-linux-agent/"+version)
	if state.PolicyETag != "" {
		req.Header.Set("If-None-Match", state.PolicyETag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return recordPolicyError(paths, state, fmt.Errorf("Policy-Download: %w", err))
	}
	defer resp.Body.Close()
	if responseETag := strings.TrimSpace(resp.Header.Get("ETag")); responseETag != "" {
		state.PolicyETag = responseETag
	}
	if resp.StatusCode == http.StatusNotModified {
		state.LastError, state.LastErrorAt = "", nil
		return savePolicyState(paths, state)
	}
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return recordPolicyError(paths, state, fmt.Errorf("Policy-Download HTTP %d", resp.StatusCode))
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return recordPolicyError(paths, state, fmt.Errorf("Policy-Download lesen: %w", err))
	}
	var download PolicyDownload
	if err := decodePolicyDownload(raw, &download); err != nil {
		var meta struct {
			PolicyVersion int64  `json:"policy_version"`
			PolicyHash    string `json:"policy_hash"`
		}
		_ = json.Unmarshal(raw, &meta)
		return rejectDownloadedPolicy(cfg, paths, state, token, client, endpoints.Report, meta.PolicyVersion, meta.PolicyHash, err)
	}
	if download.PolicyVersion != hint.DesiredVersion {
		return rejectDownloadedPolicy(cfg, paths, state, token, client, endpoints.Report, download.PolicyVersion, download.PolicyHash, errors.New("Policy-Version entspricht nicht dem gewünschten Stand"))
	}
	if err := validatePolicyDownload(download); err != nil {
		return rejectDownloadedPolicy(cfg, paths, state, token, client, endpoints.Report, download.PolicyVersion, download.PolicyHash, err)
	}
	if err := activatePolicy(paths, raw, download, state.PolicyETag, now); err != nil {
		report := newPolicyReport(download.PolicyVersion, download.PolicyHash, "error", err)
		state.PendingReport = &report
		_ = savePolicyState(paths, state)
		_ = sendPolicyReport(client, endpoints.Report, token, report)
		return recordPolicyError(paths, state, fmt.Errorf("Policy aktivieren: %w", err))
	}
	state, _ = loadPolicyState(paths)
	report := newPolicyReport(download.PolicyVersion, download.PolicyHash, "applied", nil)
	if err := sendPolicyReport(client, endpoints.Report, token, report); err != nil {
		state.PendingReport = &report
		state.LastError = limitedPolicyError(err)
		errAt := time.Now().UTC()
		state.LastErrorAt = &errAt
		return savePolicyState(paths, state)
	}
	state.PendingReport = nil
	state.LastError, state.LastErrorAt = "", nil
	return savePolicyState(paths, state)
}

func rejectDownloadedPolicy(_ AgentConfig, paths policyPaths, state PolicyState, token string, client *http.Client, reportURL string, policyVersion int64, policyHash string, cause error) error {
	report := newPolicyReport(policyVersion, policyHash, "rejected", cause)
	if policyVersion > 0 && policyHash != "" {
		if err := sendPolicyReport(client, reportURL, token, report); err != nil {
			state.PendingReport = &report
		}
	}
	return recordPolicyError(paths, state, cause)
}

func newPolicyReport(policyVersion int64, policyHash, status string, cause error) PolicyReport {
	r := PolicyReport{PolicyVersion: policyVersion, PolicyHash: policyHash, Status: status, ReportedAt: time.Now().UTC()}
	if cause != nil {
		r.Error = limitedPolicyError(cause)
	}
	return r
}

func sendPolicyReport(client *http.Client, endpoint, token string, report PolicyReport) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("User-Agent", "wsittc-linux-agent/"+version)
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("Policy-Report: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Policy-Report HTTP %d", resp.StatusCode)
	}
	return nil
}
