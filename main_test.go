package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func u64(v uint64) *uint64   { return &v }
func f64(v float64) *float64 { return &v }
func bval(v bool) *bool      { return &v }

func TestATAAttributes(t *testing.T) {
	obj := map[string]any{
		"ata_smart_attributes": map[string]any{
			"table": []any{
				map[string]any{"id": float64(5), "raw": map[string]any{"value": float64(3)}},
				map[string]any{"id": float64(9), "raw": map[string]any{"value": float64(12345)}},
				map[string]any{"id": float64(12), "raw": map[string]any{"value": float64(400)}},
				map[string]any{"id": float64(197), "raw": map[string]any{"value": float64(1)}},
			},
		},
	}
	var d Disk
	parseATAAttrs(obj, &d)
	if d.ReallocatedSectors == nil || *d.ReallocatedSectors != 3 {
		t.Fatal("reallocated parse failed")
	}
	if d.PowerOnHours == nil || *d.PowerOnHours != 12345 {
		t.Fatal("power on hours parse failed")
	}
	if d.PowerCycles == nil || *d.PowerCycles != 400 {
		t.Fatal("power cycles parse failed")
	}
	if d.PendingSectors == nil || *d.PendingSectors != 1 {
		t.Fatal("pending sectors parse failed")
	}
}

func TestSkipEfivarfs(t *testing.T) {
	if !shouldSkipFS("efivarfs") {
		t.Fatal("efivarfs must be skipped")
	}
}

func TestSmartctlExit4WithCoreDataKeepsMeasurementUsable(t *testing.T) {
	passed := true
	exitStatus := 4
	d := Disk{
		Kind:            "nvme",
		SMARTAvailable:  true,
		SMARTPassed:     &passed,
		SMARTExitStatus: &exitStatus,
		TemperatureC:    f64(40),
		PowerOnHours:    u64(2879),
		PowerCycles:     u64(3367),
		PercentageUsed:  f64(1),
		MediaErrors:     u64(0),
	}
	classifySMARTExit(&d, exitStatus)
	if d.SMARTError != "" {
		t.Fatalf("smartctl exit 4 with usable core data must not create SMARTError: %s", d.SMARTError)
	}
	if !d.SMARTAvailable {
		t.Fatal("usable SMART core data must remain available")
	}
	if len(d.SMARTTechnicalNotes) == 0 {
		t.Fatal("expected a technical note for smartctl exit 4")
	}
}

func TestSmartctlHealthFailurePreservesRawFailure(t *testing.T) {
	passed := true
	exitStatus := 8
	d := Disk{Kind: "nvme", SMARTAvailable: true, SMARTPassed: &passed, SMARTExitStatus: &exitStatus}
	classifySMARTExit(&d, exitStatus)
	if d.SMARTPassed == nil || *d.SMARTPassed {
		t.Fatal("smartctl status failure must be preserved as raw SMART passed=false")
	}
}

func TestSmartctlErrorLogCreatesTechnicalNoteOnly(t *testing.T) {
	passed := true
	exitStatus := 64
	d := Disk{Kind: "ssd", SMARTAvailable: true, SMARTPassed: &passed, SMARTExitStatus: &exitStatus}
	classifySMARTExit(&d, exitStatus)
	if len(d.SMARTTechnicalNotes) == 0 {
		t.Fatal("SMART error-log bit should create a technical note")
	}
	if d.SMARTPassed == nil || !*d.SMARTPassed {
		t.Fatal("error-log bit alone must not rewrite SMART passed raw value")
	}
}

func TestSmartctlExitStatusFromJSON(t *testing.T) {
	obj := map[string]any{"smartctl": map[string]any{"exit_status": float64(4)}}
	got, ok := smartctlExitStatus(obj, nil)
	if !ok || got != 4 {
		t.Fatalf("expected smartctl exit status 4 from JSON, got %d / %v", got, ok)
	}
}

func TestNVMeExtendedHealthFields(t *testing.T) {
	obj := map[string]any{
		"nvme_smart_health_information_log": map[string]any{
			"temperature":               float64(39),
			"power_on_hours":            float64(2879),
			"power_cycles":              float64(3367),
			"percentage_used":           float64(1),
			"available_spare":           float64(100),
			"available_spare_threshold": float64(10),
			"unsafe_shutdowns":          float64(205),
			"media_errors":              float64(0),
			"critical_warning":          float64(0),
			"num_err_log_entries":       float64(2),
			"warning_temp_time":         float64(3),
			"critical_comp_time":        float64(0),
			"data_units_read":           float64(1000),
			"data_units_written":        float64(2000),
			"host_reads":                float64(3000),
			"host_writes":               float64(4000),
			"controller_busy_time":      float64(55),
			"temperature_sensors":       []any{float64(39), float64(47)},
		},
	}
	var d Disk
	parseNVMeHealth(obj, &d)
	if d.CriticalWarning == nil || *d.CriticalWarning != 0 {
		t.Fatal("critical warning parse failed")
	}
	if d.ErrorLogEntries == nil || *d.ErrorLogEntries != 2 {
		t.Fatal("error log parse failed")
	}
	if d.WarningTempTimeMin == nil || *d.WarningTempTimeMin != 3 {
		t.Fatal("warning temp time parse failed")
	}
	if d.DataUnitsWritten == nil || *d.DataUnitsWritten != 2000 {
		t.Fatal("data units written parse failed")
	}
	if d.AvailableSpareThreshold == nil || *d.AvailableSpareThreshold != 10 {
		t.Fatal("available spare threshold parse failed")
	}
	if d.HostReadCommands == nil || *d.HostReadCommands != 3000 || d.HostWriteCommands == nil || *d.HostWriteCommands != 4000 {
		t.Fatal("host command counters parse failed")
	}
	if d.ControllerBusyTimeMin == nil || *d.ControllerBusyTimeMin != 55 {
		t.Fatal("controller busy time parse failed")
	}
	if len(d.NVMeTemperatureSensors) != 2 || d.NVMeTemperatureSensors[1] != 47 {
		t.Fatal("NVMe temperature sensors parse failed")
	}
}

func TestATARawAttributesArePreserved(t *testing.T) {
	obj := map[string]any{
		"ata_smart_attributes": map[string]any{
			"table": []any{
				map[string]any{
					"id": float64(199), "name": "UDMA_CRC_Error_Count", "value": float64(200), "worst": float64(199), "thresh": float64(0),
					"when_failed": "", "flags": map[string]any{"string": "-OSRCK"}, "raw": map[string]any{"value": float64(7), "string": "7"},
				},
			},
		},
	}
	var d Disk
	parseATAAttrs(obj, &d)
	if len(d.SMARTAttributes) != 1 {
		t.Fatalf("expected one raw SMART attribute, got %d", len(d.SMARTAttributes))
	}
	a := d.SMARTAttributes[0]
	if a.ID != 199 || a.Name != "UDMA_CRC_Error_Count" || a.Value == nil || *a.Value != 200 || a.RawValue == nil || *a.RawValue != 7 || a.Flags != "-OSRCK" {
		t.Fatalf("unexpected raw SMART attribute: %+v", a)
	}
	if d.UDMACRCErrors == nil || *d.UDMACRCErrors != 7 {
		t.Fatal("UDMA CRC convenience counter parse failed")
	}
}

func TestATAExtendedErrorCounters(t *testing.T) {
	obj := map[string]any{
		"ata_smart_attributes": map[string]any{
			"table": []any{
				map[string]any{"id": float64(187), "raw": map[string]any{"value": float64(2)}},
				map[string]any{"id": float64(188), "raw": map[string]any{"value": float64(3)}},
				map[string]any{"id": float64(196), "raw": map[string]any{"value": float64(4)}},
			},
		},
	}
	var d Disk
	parseATAAttrs(obj, &d)
	if d.ReportedUncorrectable == nil || *d.ReportedUncorrectable != 2 {
		t.Fatal("reported uncorrectable parse failed")
	}
	if d.CommandTimeouts == nil || *d.CommandTimeouts != 3 {
		t.Fatal("command timeout parse failed")
	}
	if d.ReallocationEvents == nil || *d.ReallocationEvents != 4 {
		t.Fatal("reallocation events parse failed")
	}
}

func TestParseWWN(t *testing.T) {
	obj := map[string]any{"wwn": map[string]any{"naa": float64(5), "oui": float64(0x001b44), "id": float64(0x123456789)}}
	if got := parseWWN(obj); got != "5-001b44-123456789" {
		t.Fatalf("unexpected WWN: %s", got)
	}
}

func TestCPUTemperatureSensorClassification(t *testing.T) {
	tests := []struct {
		source, label, wantType string
		wantPriority            int
		wantOK                  bool
	}{
		{"coretemp", "Package id 0", "cpu_package", 100, true},
		{"coretemp", "Core 3", "cpu_core", 60, true},
		{"k10temp", "Tdie", "cpu_die", 100, true},
		{"k10temp", "Tctl", "cpu_control", 95, true},
		{"zenpower", "Tccd1", "cpu_ccd", 60, true},
		{"nvme", "Composite", "", 0, false},
		{"amdgpu", "edge", "", 0, false},
		{"drivetemp", "temp1", "", 0, false},
		{"acpitz", "temp1", "", 0, false},
	}
	for _, tt := range tests {
		gotType, gotPriority, gotOK := classifyCPUTemperatureSensor(tt.source, tt.label)
		if gotType != tt.wantType || gotPriority != tt.wantPriority || gotOK != tt.wantOK {
			t.Fatalf("%s/%s => %s,%d,%v; want %s,%d,%v", tt.source, tt.label, gotType, gotPriority, gotOK, tt.wantType, tt.wantPriority, tt.wantOK)
		}
	}
}

func TestJSONContainsNoLocalAssessmentFields(t *testing.T) {
	s := Snapshot{
		Version: "1.0.8",
		CPU:     CPUInfo{UsagePercent: 12.3},
		Memory:  MemoryInfo{TotalBytes: 1024, UsedBytes: 512, UsedPercent: 50},
		Disks:   []Disk{{Name: "nvme0n1", Path: "/dev/nvme0n1", Kind: "nvme", SMARTPassed: bval(false)}},
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"overall_status", `"status"`, `"reasons"`, "green", "orange", "red"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("local assessment leaked into JSON: %q in %s", forbidden, text)
		}
	}
	if !strings.Contains(text, `"smart_passed":false`) {
		t.Fatal("device-reported SMART result must remain in raw data")
	}
}

func TestCounterRangeDeltaIsRawDifference(t *testing.T) {
	var r counterRange
	r.add(10)
	r.add(13)
	d, ok := r.delta()
	if !ok || d != 3 {
		t.Fatalf("expected raw delta 3, got %d/%v", d, ok)
	}
}

func TestHumanPowerOnHours(t *testing.T) {
	if got := humanPowerOnHours(89); got != "ca. 3 Tage 17 Stunden" {
		t.Fatalf("unexpected runtime text: %s", got)
	}
}

func TestParseMemoryModules(t *testing.T) {
	raw := `Memory Device
	Size: 32 GB
	Locator: Bottom-Slot 1(left)
	Bank Locator: BANK 0
	Type: DDR4
	Speed: 3200 MT/s
	Manufacturer: Samsung
	Part Number: ABC123
	Configured Memory Speed: 2933 MT/s
Memory Device
	Size: No Module Installed
	Locator: Bottom-Slot 2(right)
	Type: DDR4
`
	mods := parseMemoryModules(raw)
	if len(mods) != 1 {
		t.Fatalf("expected 1 installed module, got %d", len(mods))
	}
	m := mods[0]
	if m.Size != "32 GB" || m.Type != "DDR4" || m.ConfiguredSpeed != "2933 MT/s" {
		t.Fatalf("unexpected parsed module: %+v", m)
	}
}

func TestJoinVendorModelAvoidsDuplicateVendor(t *testing.T) {
	if got := joinVendorModel("HP", "HP ZBook 15 G6"); got != "HP ZBook 15 G6" {
		t.Fatalf("unexpected device name: %s", got)
	}
	if got := joinVendorModel("Dell Inc.", "Precision 7680"); got != "Dell Inc. Precision 7680" {
		t.Fatalf("unexpected device name: %s", got)
	}
}

func TestFilesystemUsageSeparatesFreeAndAvailable(t *testing.T) {
	total, used, free, available, usedPct := filesystemUsage(1000, 300, 250, 4096)
	if total != 4096000 || free != 1228800 || available != 1024000 {
		t.Fatalf("unexpected filesystem byte values: total=%d used=%d free=%d available=%d", total, used, free, available)
	}
	if used != 2867200 {
		t.Fatalf("expected used bytes based on Bfree, got %d", used)
	}
	if usedPct != 73.7 {
		t.Fatalf("expected df-like used percent 73.7, got %.1f", usedPct)
	}
}

func TestV108RawSystemFieldsMarshal(t *testing.T) {
	freq := 2700.0
	speed := uint64(1000)
	s := Snapshot{
		Version:     "1.0.8",
		CPU:         CPUInfo{UsagePercent: 1.2, FrequencyMHz: &freq},
		Memory:      MemoryInfo{TotalBytes: 1024, AvailableBytes: 512, FreeBytes: 256, CachedBytes: 128, BuffersBytes: 64, SwapFreeBytes: 100},
		Filesystems: []Filesystem{{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 1000, UsedBytes: 400, FreeBytes: 600, AvailableBytes: 550, UsedPercent: 42.1}},
		DiskIO:      []DiskIOCounter{{Name: "sda", Reads: 10, Writes: 20, ReadTimeMS: 30, WriteTimeMS: 40, IOInProgress: 1, IOTimeMS: 50, WeightedIOTimeMS: 60}},
		Network:     []NetworkCounter{{Interface: "eth0", MAC: "00:11:22:33:44:55", State: "up", SpeedMbps: &speed, RXPackets: 100, TXPackets: 200}},
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, required := range []string{"frequency_mhz", "cached_bytes", "buffers_bytes", "available_bytes", "read_time_ms", "weighted_io_time_ms", "rx_packets", "tx_packets", "speed_mbps"} {
		if !strings.Contains(text, `"`+required+`"`) {
			t.Fatalf("missing v1.0.8 raw field %s in %s", required, text)
		}
	}
}

func TestAgentConfigDefaults(t *testing.T) {
	cfg, err := loadAgentConfig(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SystemInterval != 5*time.Minute || cfg.DiskInterval != 120*time.Minute {
		t.Fatalf("unexpected defaults: system=%s disk=%s", cfg.SystemInterval, cfg.DiskInterval)
	}
	if cfg.MaintenanceSystemInterval != time.Minute || cfg.MaintenanceDiskInterval != 10*time.Minute || cfg.MaintenanceDefaultDuration != 2*time.Hour {
		t.Fatalf("unexpected maintenance defaults: %+v", cfg)
	}
}

func TestAgentConfigParsing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	data := `[intervals]
system = "10m"
disk = "240m"

[maintenance]
system = "2m"
disk = "15m"
default_duration = "3h"
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadAgentConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SystemInterval != 10*time.Minute || cfg.DiskInterval != 4*time.Hour || cfg.MaintenanceSystemInterval != 2*time.Minute || cfg.MaintenanceDiskInterval != 15*time.Minute || cfg.MaintenanceDefaultDuration != 3*time.Hour {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestAgentConfigRejectsUnsafeIntervals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte("[intervals]\nsystem = \"30s\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAgentConfig(path); err == nil {
		t.Fatal("expected system interval below 1 minute to be rejected")
	}
}

func TestMaintenanceStateExpiresAutomatically(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 8, 22, 9, 0, 0, 0, time.Local)
	state := MaintenanceState{StartedAt: now.Add(-2 * time.Hour), Until: now.Add(-time.Minute)}
	if err := saveMaintenanceState(dir, state); err != nil {
		t.Fatal(err)
	}
	if _, active := activeMaintenanceState(dir, now); active {
		t.Fatal("expired maintenance state must not remain active")
	}
	if _, err := os.Stat(maintenanceStatePath(dir)); !os.IsNotExist(err) {
		t.Fatal("expired maintenance state should be removed")
	}
}

func TestExpiredMaintenanceStateIsClearedByScheduler(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, "state")
	historyDir := filepath.Join(root, "history")
	configPath := filepath.Join(root, "config.toml")
	if err := os.WriteFile(configPath, []byte("[intervals]\nsystem = \"5m\"\ndisk = \"120m\"\n\n[maintenance]\nsystem = \"1m\"\ndisk = \"10m\"\ndefault_duration = \"2h\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 22, 10, 0, 0, 0, time.UTC)
	state := MaintenanceState{StartedAt: now.Add(-10 * time.Minute), Until: now.Add(-time.Minute)}
	if err := saveMaintenanceState(stateDir, state); err != nil {
		t.Fatal(err)
	}
	if mode, detailed := activeMeasurementMode(stateDir, now); mode != "normal" || detailed {
		t.Fatalf("expired maintenance must resolve to normal mode, got %s detailed=%v", mode, detailed)
	}
	if _, err := os.Stat(maintenanceStatePath(stateDir)); err != nil {
		t.Fatalf("mode lookup must leave expired state for scheduler transition logging: %v", err)
	}
	if err := os.MkdirAll(historyDir, 0755); err != nil {
		t.Fatal(err)
	}
	recent := now.Add(-30 * time.Second).Format(time.RFC3339Nano)
	line := []byte(`{"timestamp":"` + recent + `"}` + "\n")
	if err := os.WriteFile(filepath.Join(historyDir, "fast.jsonl"), line, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(historyDir, "health.jsonl"), line, 0644); err != nil {
		t.Fatal(err)
	}
	if err := runScheduled(configPath, historyDir, filepath.Join(root, "outbox"), stateDir, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(maintenanceStatePath(stateDir)); !os.IsNotExist(err) {
		t.Fatal("scheduler must remove expired maintenance state after transition")
	}
}

func TestHistoryMeasurementDue(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fast.jsonl")
	now := time.Date(2026, 8, 22, 9, 0, 0, 0, time.UTC)
	line := `{"timestamp":"2026-08-22T08:56:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0644); err != nil {
		t.Fatal(err)
	}
	due, err := historyMeasurementDue(dir, "fast", 5*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if due {
		t.Fatal("measurement after 4 minutes must not be due for a 5-minute interval")
	}
	due, err = historyMeasurementDue(dir, "fast", 5*time.Minute, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !due {
		t.Fatal("measurement after 6 minutes must be due")
	}
}

func TestV109StableIDsIgnoreChangingKernelDiskPathWhenSerialExists(t *testing.T) {
	a := Disk{Path: "/dev/nvme0n1", Model: "WD Test", Serial: "ABC123", CapacityBytes: 1000}
	b := Disk{Path: "/dev/nvme1n1", Model: "WD Test", Serial: "ABC123", CapacityBytes: 1000}
	ida, sourceA := diskStableIdentity(a)
	idb, sourceB := diskStableIdentity(b)
	if sourceA != "serial" || sourceB != "serial" {
		t.Fatalf("expected serial identity source, got %s / %s", sourceA, sourceB)
	}
	if ida != idb {
		t.Fatalf("stable disk id changed with kernel path: %s != %s", ida, idb)
	}
}

func TestV109SerialIdentityRemainsCanonicalWhenWWNAppearsLater(t *testing.T) {
	withoutWWN := Disk{Path: "/dev/nvme0n1", Model: "WDC PC SN730 SDBPNTY-1T00-1006", Serial: "21482Q800277", CapacityBytes: 1024209543168}
	withWWN := withoutWWN
	withWWN.WWN = "eui.0011223344556677"

	idA, sourceA := diskStableIdentity(withoutWWN)
	idB, sourceB := diskStableIdentity(withWWN)
	if sourceA != "serial" || sourceB != "serial" {
		t.Fatalf("serial must stay canonical even when WWN is available: %s / %s", sourceA, sourceB)
	}
	if idA != idB {
		t.Fatalf("disk id changed when WWN appeared later: %s != %s", idA, idB)
	}
	if idA != "disk_b057522f50d02cec53b3b2c3ce85e2eb" {
		t.Fatalf("unexpected canonical v1.0.9 disk id: %s", idA)
	}
}

func TestV109NetworkIdentityUsesMAC(t *testing.T) {
	a := NetworkCounter{Interface: "eth0", MAC: "00:11:22:33:44:55"}
	b := NetworkCounter{Interface: "enp3s0", MAC: "00:11:22:33:44:55"}
	ida, sourceA := networkStableIdentity(a)
	idb, sourceB := networkStableIdentity(b)
	if sourceA != "mac" || sourceB != "mac" || ida != idb {
		t.Fatalf("MAC-based network identity must survive interface renaming: %s/%s vs %s/%s", ida, sourceA, idb, sourceB)
	}
}

func TestV109PayloadSchemaAndSeparation(t *testing.T) {
	now := time.Date(2026, 8, 22, 9, 30, 0, 0, time.FixedZone("CEST", 2*60*60))
	snap := Snapshot{
		Version:   "1.0.9",
		Timestamp: now,
		Hostname:  "testhost",
		OS:        OSInfo{Name: "Debian GNU/Linux", Version: "13", Arch: "amd64"},
		Hardware: HardwareInfo{
			System: SystemHardware{Vendor: "HP", Product: "Test Workstation"},
			CPU:    CPUHardware{Vendor: "GenuineIntel", Model: "Test CPU", Sockets: 1, PhysicalCores: 6, LogicalCPUs: 12},
			Memory: MemoryHardware{TotalBytes: 1024},
		},
		Uptime: UptimeInfo{Seconds: 100},
		CPU:    CPUInfo{UsagePercent: 1.2, Cores: 12},
		Memory: MemoryInfo{TotalBytes: 1024, AvailableBytes: 768, UsedBytes: 256, UsedPercent: 25},
		Disks: []Disk{{
			Name: "nvme0n1", Path: "/dev/nvme0n1", Model: "WD Test", Serial: "ABC123", Kind: "nvme", CapacityBytes: 1000,
			SMARTAvailable: true, SMARTPassed: bval(true), TemperatureC: f64(35),
		}},
		DiskIO:  []DiskIOCounter{{Name: "nvme0n1", Reads: 10}},
		Network: []NetworkCounter{{Interface: "eth0", MAC: "00:11:22:33:44:55", RXBytes: 100}},
	}
	payload := buildWSITTCPayload(snap)
	if payload.SchemaVersion != "1.0" || payload.MessageType != "full_snapshot" {
		t.Fatalf("unexpected schema envelope: %+v", payload)
	}
	if payload.MessageID == "" || payload.Agent.InstanceID == "" || payload.Device.ID == "" {
		t.Fatal("stable envelope IDs must not be empty")
	}
	if len(payload.Inventory.Disks) != 1 || len(payload.Measurements.Disks) != 1 {
		t.Fatal("disk inventory and disk measurements must both be present")
	}
	if payload.Inventory.Disks[0].ID != payload.Measurements.Disks[0].DiskID {
		t.Fatal("disk measurement must reference inventory disk by stable id")
	}
	if payload.Measurements.DiskIO[0].DiskID != payload.Inventory.Disks[0].ID {
		t.Fatal("disk I/O must reference stable disk id")
	}
	if payload.Inventory.NetworkInterfaces[0].ID != payload.Measurements.Network[0].InterfaceID {
		t.Fatal("network measurement must reference inventory interface by stable id")
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"overall_status", `"status"`, `"reasons"`, "green", "orange", "red"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("local assessment leaked into v1.0 schema: %q in %s", forbidden, text)
		}
	}
}

func TestV109NormalSystemPayloadIsCompact(t *testing.T) {
	freq := 1200.0
	temp := 50.0
	carrier := true
	speed := uint64(1000)
	mtu := uint64(1500)
	fast := FastSnapshot{
		Version: "1.0.9", Timestamp: time.Now(), Hostname: "testhost", Uptime: UptimeInfo{Seconds: 60},
		CPU: CPUInfo{UsagePercent: 10, Load1: 1, Load5: 2, Load15: 3, Cores: 4, FrequencyMHz: &freq, TemperatureC: &temp,
			TemperatureSource: "coretemp", TemperatureLabel: "Package id 0", TemperatureSensors: []TemperatureSensor{{Type: "cpu_core", Source: "coretemp", Label: "Core 0", TemperatureC: 49}}},
		Memory:      MemoryInfo{TotalBytes: 1000, AvailableBytes: 700, FreeBytes: 500, UsedBytes: 300, UsedPercent: 30, CachedBytes: 100, BuffersBytes: 20, SwapTotalBytes: 200, SwapFreeBytes: 150, SwapUsedBytes: 50, SwapUsedPct: 25},
		Filesystems: []Filesystem{{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 1000, UsedBytes: 300, FreeBytes: 700, AvailableBytes: 650, UsedPercent: 31.6}},
		DiskIO:      []DiskIOCounter{{Name: "sda", ReadBytes: 10, WriteBytes: 20, Reads: 30, Writes: 40, ReadTimeMS: 50, WriteTimeMS: 60, IOInProgress: 1, IOTimeMS: 70, WeightedIOTimeMS: 80}},
		Network:     []NetworkCounter{{Interface: "eth0", MAC: "00:11:22:33:44:55", State: "up", Carrier: &carrier, SpeedMbps: &speed, MTU: &mtu, RXBytes: 100, TXBytes: 200, RXPackets: 3, TXPackets: 4}},
	}
	disks := []Disk{{Name: "sda", Path: "/dev/sda", Serial: "SER1", Model: "Disk"}}
	payload := buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, disks, "normal", false)
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, required := range []string{`"message_type":"system_measurement"`, `"mode":"normal"`, `"detail_level":"compact"`, `"temperature_c":50`, `"read_bytes":10`, `"rx_bytes":100`} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing compact field %s in %s", required, text)
		}
	}
	for _, forbidden := range []string{`temperature_sensors`, `cached_bytes`, `buffers_bytes`, `reads_completed`, `weighted_io_time_ms`, `rx_packets`, `speed_mbps`, `"mtu"`} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("detailed field leaked into normal payload: %s in %s", forbidden, text)
		}
	}
}

func TestV109MaintenanceSystemPayloadIsDetailed(t *testing.T) {
	carrier := true
	speed := uint64(1000)
	mtu := uint64(1500)
	fast := FastSnapshot{
		Version: "1.0.9", Timestamp: time.Now(), Hostname: "testhost", Uptime: UptimeInfo{Seconds: 60},
		CPU:     CPUInfo{UsagePercent: 10, Cores: 4, TemperatureSensors: []TemperatureSensor{{Type: "cpu_core", Source: "coretemp", Label: "Core 0", TemperatureC: 49}}},
		Memory:  MemoryInfo{TotalBytes: 1000, AvailableBytes: 700, UsedBytes: 300, UsedPercent: 30, CachedBytes: 100, BuffersBytes: 20},
		DiskIO:  []DiskIOCounter{{Name: "sda", ReadBytes: 10, Reads: 30, WeightedIOTimeMS: 80}},
		Network: []NetworkCounter{{Interface: "eth0", MAC: "00:11:22:33:44:55", Carrier: &carrier, SpeedMbps: &speed, MTU: &mtu, RXPackets: 3}},
	}
	disks := []Disk{{Name: "sda", Path: "/dev/sda", Serial: "SER1", Model: "Disk"}}
	payload := buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, disks, "maintenance", true)
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, required := range []string{`"mode":"maintenance"`, `"detail_level":"detailed"`, `temperature_sensors`, `cached_bytes`, `buffers_bytes`, `reads_completed`, `weighted_io_time_ms`, `rx_packets`, `speed_mbps`, `"mtu"`} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing maintenance detail %s in %s", required, text)
		}
	}
}

func TestV109DiskPayloadDepthDiffersByMode(t *testing.T) {
	d := Disk{Name: "nvme0n1", Path: "/dev/nvme0n1", Serial: "SER1", Model: "NVMe", Kind: "nvme", SMARTAvailable: true,
		SMARTPassed: bval(true), TemperatureC: f64(40), PowerOnHours: u64(100), MediaErrors: u64(0), HostReadCommands: u64(500), DataUnitsRead: u64(600),
		NVMeTemperatureSensors: []float64{40, 42}, SMARTAttributes: []SMARTAttribute{{ID: 5, RawValue: u64(0)}}, SMARTExitStatus: func() *int { v := 4; return &v }(),
	}
	snap := Snapshot{Timestamp: time.Now(), Hostname: "testhost", OS: OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, Disks: []Disk{d}}
	normal, err := json.Marshal(buildDiskMeasurementMessage(snap, "normal", false))
	if err != nil {
		t.Fatal(err)
	}
	normalText := string(normal)
	for _, required := range []string{`"mode":"normal"`, `"detail_level":"compact"`, `"power_on_hours":100`, `"media_errors":0`} {
		if !strings.Contains(normalText, required) {
			t.Fatalf("missing normal disk field %s in %s", required, normalText)
		}
	}
	for _, forbidden := range []string{`host_read_commands`, `data_units_read`, `nvme_temperature_sensors_c`, `smart_attributes`, `smartctl_exit_status`} {
		if strings.Contains(normalText, forbidden) {
			t.Fatalf("maintenance-only disk field leaked into normal payload: %s", forbidden)
		}
	}

	detailed, err := json.Marshal(buildDiskMeasurementMessage(snap, "maintenance", true))
	if err != nil {
		t.Fatal(err)
	}
	detailedText := string(detailed)
	for _, required := range []string{`"mode":"maintenance"`, `"detail_level":"detailed"`, `host_read_commands`, `data_units_read`, `nvme_temperature_sensors_c`, `smart_attributes`, `smartctl_exit_status`} {
		if !strings.Contains(detailedText, required) {
			t.Fatalf("missing maintenance disk field %s in %s", required, detailedText)
		}
	}
}

func TestV109InventoryDoesNotTreatMountpointsAsStaticHardware(t *testing.T) {
	snap := Snapshot{
		Timestamp: time.Now(), Hostname: "testhost", OS: OSInfo{Name: "Debian", Version: "13", Arch: "amd64"},
		Hardware: HardwareInfo{CPU: CPUHardware{Vendor: "GenuineIntel", Model: "CPU", Sockets: 1, PhysicalCores: 4}, Memory: MemoryHardware{TotalBytes: 1024}},
		Disks:    []Disk{{Name: "sda", Path: "/dev/sda", Serial: "SER1", Model: "Disk", CapacityBytes: 1000, Mountpoints: []string{"/"}}},
	}
	b, err := json.Marshal(buildInventoryMessage(snap, "normal"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	if strings.Contains(text, `mountpoints`) {
		t.Fatalf("dynamic mountpoints must not be part of inventory: %s", text)
	}
	for _, required := range []string{`"message_type":"inventory"`, `"id_source":"cpu_signature"`} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing inventory metadata %s in %s", required, text)
		}
	}
}

func TestV110JournalDefaults(t *testing.T) {
	cfg, err := loadAgentConfig(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.JournalLookback != 15*time.Minute || cfg.JournalMaxEvents != 100 {
		t.Fatalf("unexpected journal defaults: lookback=%s max=%d", cfg.JournalLookback, cfg.JournalMaxEvents)
	}
}

func TestV110JournalConfigParsing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := `[diagnostics]
journal_lookback = "30m"
journal_max_events = 250
`
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadAgentConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.JournalLookback != 30*time.Minute || cfg.JournalMaxEvents != 250 {
		t.Fatalf("unexpected journal config: lookback=%s max=%d", cfg.JournalLookback, cfg.JournalMaxEvents)
	}
}

func TestV110JournalConfigRejectsUnsafeValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[diagnostics]\njournal_lookback = \"30s\"\njournal_max_events = 1001\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAgentConfig(path); err == nil {
		t.Fatal("expected unsafe journal settings to be rejected")
	}
}

func TestV110ParseJournalEvent(t *testing.T) {
	line := []byte(`{"__REALTIME_TIMESTAMP":"1787385600123456","_BOOT_ID":"boot123","_SYSTEMD_UNIT":"wsittc-agent-scheduler.service","SYSLOG_IDENTIFIER":"wsittc-agent","_COMM":"wsittc-agent","_TRANSPORT":"stdout","PRIORITY":"4","MESSAGE":"Technischer Testhinweis"}`)
	event, meta, ok := parseJournalJSONLine(line)
	if !ok {
		t.Fatal("journal event was not parsed")
	}
	if event.ID == "" || event.Source != "wsittc_agent" || event.Unit != "wsittc-agent-scheduler.service" || event.Priority != 4 || event.PriorityName != "warning" || event.Message != "Technischer Testhinweis" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if meta.Identifier != "wsittc-agent" || meta.Comm != "wsittc-agent" {
		t.Fatalf("unexpected parse metadata: %+v", meta)
	}
}

func TestV110JournalMessageIsTruncated(t *testing.T) {
	longMessage := strings.Repeat("x", 2200)
	line, err := json.Marshal(map[string]string{
		"__REALTIME_TIMESTAMP": "1787385600123456",
		"_BOOT_ID":             "boot123",
		"_TRANSPORT":           "kernel",
		"PRIORITY":             "3",
		"MESSAGE":              longMessage,
	})
	if err != nil {
		t.Fatal(err)
	}
	event, _, ok := parseJournalJSONLine(line)
	if !ok {
		t.Fatal("journal event was not parsed")
	}
	if !event.Truncated || len([]rune(event.Message)) != 2048 || event.Source != "kernel" {
		t.Fatalf("message truncation/source failed: truncated=%v len=%d source=%s", event.Truncated, len([]rune(event.Message)), event.Source)
	}
}

func TestV110JournalEventsOnlyInDetailedSystemPayload(t *testing.T) {
	fast := FastSnapshot{
		Version:   "1.0.10",
		Timestamp: time.Now(),
		Hostname:  "testhost",
		Uptime:    UptimeInfo{Seconds: 60},
		CPU:       CPUInfo{UsagePercent: 1.0},
		Memory:    MemoryInfo{TotalBytes: 1024},
		JournalEvents: []JournalEvent{{
			ID: "event_test", Timestamp: time.Now(), Source: "kernel", Priority: 4, PriorityName: "warning", Message: "test warning",
		}},
	}
	normal, err := json.Marshal(buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, nil, "normal", false))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(normal), "journal_events") || strings.Contains(string(normal), "test warning") {
		t.Fatalf("journal diagnostics leaked into compact normal payload: %s", string(normal))
	}

	detailed, err := json.Marshal(buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, nil, "maintenance", true))
	if err != nil {
		t.Fatal(err)
	}
	text := string(detailed)
	for _, required := range []string{`"mode":"maintenance"`, `"detail_level":"detailed"`, `"journal_events"`, `"source":"kernel"`, `"message":"test warning"`} {
		if !strings.Contains(text, required) {
			t.Fatalf("missing maintenance journal field %s in %s", required, text)
		}
	}
}

func TestV110PrepareFastForNormalDropsJournalData(t *testing.T) {
	fast := FastSnapshot{
		JournalEvents: []JournalEvent{{ID: "event_test", Message: "warning"}},
		JournalError:  "test error",
	}
	compact := prepareFastForMode(fast, "normal", false)
	if len(compact.JournalEvents) != 0 || compact.JournalError != "" {
		t.Fatalf("normal mode must drop journal data: %+v", compact)
	}
}

func TestV1101DetailedDiagnosticsUsesEmptyJournalArray(t *testing.T) {
	fast := FastSnapshot{
		Version:   "1.0.10.2",
		Timestamp: time.Now(),
		Hostname:  "testhost",
		Uptime:    UptimeInfo{Seconds: 60},
		CPU:       CPUInfo{UsagePercent: 1.0},
		Memory:    MemoryInfo{TotalBytes: 1024},
	}
	data, err := json.Marshal(buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, nil, "maintenance", true))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"diagnostics":{"journal_events":[]}`) {
		t.Fatalf("detailed payload must expose an empty journal_events array, got %s", text)
	}
}

func TestV1101MaintenanceEventTypes(t *testing.T) {
	cases := []struct {
		message string
		want    string
	}{
		{"Wartungsmodus aktiviert bis 22.08.2026 12:00:00 | System 1m0s | Datenträger 10m0s", "maintenance_started"},
		{"Wartungsmodus automatisch beendet; Normalbetrieb wieder aktiv | System 5m0s | Datenträger 2h0m0s", "maintenance_ended"},
		{"Wartungsmodus manuell beendet; Normalbetrieb wieder aktiv | System 5m0s | Datenträger 2h0m0s", "maintenance_ended_manual"},
	}
	for _, tc := range cases {
		if got := journalEventType("wsittc_agent", tc.message); got != tc.want {
			t.Fatalf("event type for %q = %q, want %q", tc.message, got, tc.want)
		}
	}
	if got := journalEventType("kernel", "Wartungsmodus aktiviert"); got != "" {
		t.Fatalf("non-agent event must not receive maintenance event type, got %q", got)
	}
}

func TestV1011DailyHistoryIsAppendOnlyAndLegacyReadable(t *testing.T) {
	dir := t.TempDir()
	ts := time.Date(2026, 8, 22, 12, 0, 0, 0, time.Local)
	if err := appendFastHistory(dir, FastSnapshot{Timestamp: ts, Hostname: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := appendFastHistory(dir, FastSnapshot{Timestamp: ts.Add(time.Minute), Hostname: "test"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "fast-2026-08-22.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(strings.TrimSpace(string(data)), "\n") + 1; got != 2 {
		t.Fatalf("expected 2 append-only history lines, got %d", got)
	}
	legacy := filepath.Join(dir, "fast.jsonl")
	if err := os.WriteFile(legacy, []byte(`{"timestamp":"2026-08-22T11:00:00Z"}`+"\n"), 0640); err != nil {
		t.Fatal(err)
	}
	paths, err := historyFiles(dir, "fast")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 {
		t.Fatalf("expected daily + legacy history file, got %v", paths)
	}
}

func TestV1011OutboxSuccessfulDeliveryDeletesAcknowledgedMessage(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("secret-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var received int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received++
		if r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Errorf("unexpected authorization header: %q", r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-WSITTC-Schema-Version") != schemaVersion {
			t.Errorf("missing schema header")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "system_measurement", MessageID: "msg_test", CollectedAt: time.Now()}
	if _, err := enqueuePayload(dir, payload); err != nil {
		t.Fatal(err)
	}
	cfg := defaultAgentConfig()
	cfg.TransportEnabled = true
	cfg.TransportEndpoint = server.URL
	cfg.TransportTokenFile = tokenFile
	if err := validateAgentConfig(cfg); err != nil {
		t.Fatalf("localhost HTTP test endpoint should be valid: %v", err)
	}
	result, err := syncOutbox(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	if received != 1 || result.Sent != 1 || result.Remaining != 0 {
		t.Fatalf("unexpected sync result: received=%d result=%+v", received, result)
	}
	paths, err := outboxFiles(dir)
	if err != nil || len(paths) != 0 {
		t.Fatalf("acknowledged message must be deleted, paths=%v err=%v", paths, err)
	}
}

func TestV1011OutboxKeepsMessageWhenServerRejectsIt(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("secret-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "temporary failure", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "disk_measurement", MessageID: "msg_keep", CollectedAt: time.Now()}
	if _, err := enqueuePayload(dir, payload); err != nil {
		t.Fatal(err)
	}
	cfg := defaultAgentConfig()
	cfg.TransportEnabled = true
	cfg.TransportEndpoint = server.URL
	cfg.TransportTokenFile = tokenFile
	result, err := syncOutbox(cfg, dir)
	if err == nil {
		t.Fatal("expected HTTP error")
	}
	if result.Sent != 0 || result.Remaining != 1 {
		t.Fatalf("unexpected result after failed delivery: %+v", result)
	}
	paths, err := outboxFiles(dir)
	if err != nil || len(paths) != 1 {
		t.Fatalf("rejected message must remain queued, paths=%v err=%v", paths, err)
	}
}

func TestV1011TransportRequiresHTTPSExceptLocalhost(t *testing.T) {
	cfg := defaultAgentConfig()
	cfg.TransportEnabled = true
	cfg.TransportEndpoint = "http://example.com/api/v1/agent/messages"
	cfg.TransportTokenFile = "/tmp/token"
	if err := validateAgentConfig(cfg); err == nil {
		t.Fatal("non-local HTTP endpoint must be rejected")
	}
	cfg.TransportEndpoint = "https://example.com/api/v1/agent/messages"
	if err := validateAgentConfig(cfg); err != nil {
		t.Fatalf("HTTPS endpoint should be accepted: %v", err)
	}
}

func TestV1012CorruptOutboxMessageIsQuarantinedAndDoesNotBlockLaterMessages(t *testing.T) {
	dir := t.TempDir()
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(tokenFile, []byte("test-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "20260822T100000.000000000Z_msg_bad.json")
	if err := os.WriteFile(bad, []byte("{not-json\n"), 0640); err != nil {
		t.Fatal(err)
	}
	payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "inventory", MessageID: "msg_good", CollectedAt: time.Now(), Mode: "normal", DetailLevel: "detailed"}
	good, err := enqueuePayload(dir, payload)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	cfg := defaultAgentConfig()
	cfg.TransportEnabled = true
	cfg.TransportEndpoint = server.URL
	cfg.TransportTokenFile = tokenFile
	cfg.TransportBatchSize = 20
	result, err := syncOutbox(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	if result.Quarantined != 1 || result.Sent != 1 || result.Remaining != 0 {
		t.Fatalf("unexpected sync result: %+v", result)
	}
	if _, err := os.Stat(good); !os.IsNotExist(err) {
		t.Fatalf("valid acknowledged message should be removed, stat err=%v", err)
	}
	failed := filepath.Join(dir, "failed", filepath.Base(bad))
	if _, err := os.Stat(failed); err != nil {
		t.Fatalf("corrupt message should be quarantined: %v", err)
	}
}

func TestV1012VerifyOutboxDetectsMalformedMessage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("not json"), 0640); err != nil {
		t.Fatal(err)
	}
	payload := WSITTCPayload{SchemaVersion: schemaVersion, MessageType: "inventory", MessageID: "msg_ok", CollectedAt: time.Now(), Mode: "normal", DetailLevel: "detailed"}
	if _, err := enqueuePayload(dir, payload); err != nil {
		t.Fatal(err)
	}
	valid, invalid, err := verifyOutbox(dir)
	if err != nil {
		t.Fatal(err)
	}
	if valid != 1 || invalid != 1 {
		t.Fatalf("expected 1 valid/1 invalid, got %d/%d", valid, invalid)
	}
}

func TestV10121CompactFastHistoryOmitsUncollectedDetailFields(t *testing.T) {
	carrier := true
	speed := uint64(1000)
	mtu := uint64(1500)
	fast := FastSnapshot{
		Version: "1.0.12.1", Timestamp: time.Now(), Mode: "normal", DetailLevel: "compact", Hostname: "test",
		Memory:      MemoryInfo{TotalBytes: 1000, AvailableBytes: 700, FreeBytes: 500, UsedBytes: 300, UsedPercent: 30, CachedBytes: 100, BuffersBytes: 20, SwapTotalBytes: 200, SwapFreeBytes: 150},
		Filesystems: []Filesystem{{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 1000, UsedBytes: 300, FreeBytes: 700, AvailableBytes: 650, UsedPercent: 31.6}},
		DiskIO:      []DiskIOCounter{{Name: "sda", ReadBytes: 10, WriteBytes: 20, Reads: 30, Writes: 40, ReadTimeMS: 50, WriteTimeMS: 60, IOInProgress: 0, IOTimeMS: 70, WeightedIOTimeMS: 80}},
		Network:     []NetworkCounter{{Interface: "eth0", State: "up", Carrier: &carrier, SpeedMbps: &speed, MTU: &mtu, RXBytes: 100, TXBytes: 200, RXPackets: 0, TXPackets: 0}},
	}
	b, err := marshalFastHistorySnapshot(fast)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, forbidden := range []string{"free_bytes", "cached_bytes", "buffers_bytes", "swap_free_bytes", "reads_completed", "writes_completed", "read_time_ms", "write_time_ms", "io_in_progress", "weighted_io_time_ms", "carrier", "speed_mbps", "mtu", "rx_packets", "tx_packets", "journal_events"} {
		if strings.Contains(text, `"`+forbidden+`"`) {
			t.Fatalf("compact history contains intentionally uncollected detail field %s: %s", forbidden, text)
		}
	}
	for _, required := range []string{`"rx_bytes":100`, `"tx_bytes":200`, `"io_time_ms":70`, `"available_bytes":650`} {
		if !strings.Contains(text, required) {
			t.Fatalf("compact history missing core field %s: %s", required, text)
		}
	}
}

func TestV10121DetailedFastHistoryPreservesRealZeroValues(t *testing.T) {
	carrier := false
	zeroSpeed := uint64(0)
	mtu := uint64(1500)
	fast := FastSnapshot{
		Version: "1.0.12.1", Timestamp: time.Now(), Mode: "maintenance", DetailLevel: "detailed", Hostname: "test",
		Memory:      MemoryInfo{TotalBytes: 1000, AvailableBytes: 0, FreeBytes: 0, UsedBytes: 1000, UsedPercent: 100, CachedBytes: 0, BuffersBytes: 0, SwapTotalBytes: 200, SwapFreeBytes: 0, SwapUsedBytes: 200, SwapUsedPct: 100},
		Filesystems: []Filesystem{{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 1000, UsedBytes: 1000, FreeBytes: 0, AvailableBytes: 0, UsedPercent: 100}},
		DiskIO:      []DiskIOCounter{{Name: "sda", ReadBytes: 0, WriteBytes: 0, Reads: 0, Writes: 0, ReadTimeMS: 0, WriteTimeMS: 0, IOInProgress: 0, IOTimeMS: 0, WeightedIOTimeMS: 0}},
		Network:     []NetworkCounter{{Interface: "eth0", State: "down", Carrier: &carrier, SpeedMbps: &zeroSpeed, MTU: &mtu, RXBytes: 0, TXBytes: 0, RXPackets: 0, TXPackets: 0}},
	}
	b, err := marshalFastHistorySnapshot(fast)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, required := range []string{`"free_bytes":0`, `"cached_bytes":0`, `"buffers_bytes":0`, `"swap_free_bytes":0`, `"reads_completed":0`, `"writes_completed":0`, `"read_time_ms":0`, `"write_time_ms":0`, `"io_in_progress":0`, `"weighted_io_time_ms":0`, `"rx_packets":0`, `"tx_packets":0`, `"journal_events":[]`} {
		if !strings.Contains(text, required) {
			t.Fatalf("detailed history lost real zero field %s: %s", required, text)
		}
	}
}

func TestV10121DetailedSchemaPreservesRealZeroDetailValues(t *testing.T) {
	carrier := false
	zeroSpeed := uint64(0)
	mtu := uint64(1500)
	fast := FastSnapshot{
		Version: "1.0.12.1", Timestamp: time.Now(), Hostname: "test", Uptime: UptimeInfo{},
		Memory:      MemoryInfo{TotalBytes: 1000, AvailableBytes: 0, FreeBytes: 0, UsedBytes: 1000, UsedPercent: 100, CachedBytes: 0, BuffersBytes: 0, SwapTotalBytes: 200, SwapFreeBytes: 0, SwapUsedBytes: 200, SwapUsedPct: 100},
		Filesystems: []Filesystem{{Device: "/dev/sda1", Mountpoint: "/", FSType: "ext4", TotalBytes: 1000, UsedBytes: 1000, FreeBytes: 0, AvailableBytes: 0, UsedPercent: 100}},
		DiskIO:      []DiskIOCounter{{Name: "sda", Reads: 0, Writes: 0, ReadTimeMS: 0, WriteTimeMS: 0, IOInProgress: 0, WeightedIOTimeMS: 0}},
		Network:     []NetworkCounter{{Interface: "eth0", Carrier: &carrier, SpeedMbps: &zeroSpeed, MTU: &mtu, RXPackets: 0, TXPackets: 0}},
	}
	disks := []Disk{{Name: "sda", Path: "/dev/sda", Serial: "SER1", Model: "Disk"}}
	payload := buildSystemMeasurementMessage(fast, OSInfo{Name: "Debian", Version: "13", Arch: "amd64"}, disks, "maintenance", true)
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, required := range []string{`"free_bytes":0`, `"cached_bytes":0`, `"buffers_bytes":0`, `"swap_free_bytes":0`, `"reads_completed":0`, `"writes_completed":0`, `"read_time_ms":0`, `"write_time_ms":0`, `"io_in_progress":0`, `"weighted_io_time_ms":0`, `"rx_packets":0`, `"tx_packets":0`} {
		if !strings.Contains(text, required) {
			t.Fatalf("detailed schema lost real zero field %s: %s", required, text)
		}
	}
}
