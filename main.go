package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const version = "1.0.13"
const schemaVersion = "1.0"

type Snapshot struct {
	Version     string           `json:"agent_version"`
	Timestamp   time.Time        `json:"timestamp"`
	Mode        string           `json:"mode,omitempty"`
	DetailLevel string           `json:"detail_level,omitempty"`
	Hostname    string           `json:"hostname"`
	OS          OSInfo           `json:"os"`
	Hardware    HardwareInfo     `json:"hardware"`
	Uptime      UptimeInfo       `json:"uptime"`
	CPU         CPUInfo          `json:"cpu"`
	Memory      MemoryInfo       `json:"memory"`
	Filesystems []Filesystem     `json:"filesystems"`
	DiskIO      []DiskIOCounter  `json:"disk_io"`
	Network     []NetworkCounter `json:"network"`
	Disks       []Disk           `json:"disks"`
	Notes       []string         `json:"notes,omitempty"`
}

type WSITTCPayload struct {
	SchemaVersion string              `json:"schema_version"`
	MessageType   string              `json:"message_type"`
	MessageID     string              `json:"message_id"`
	CollectedAt   time.Time           `json:"collected_at"`
	Mode          string              `json:"mode"`
	DetailLevel   string              `json:"detail_level"`
	Agent         AgentIdentity       `json:"agent"`
	Device        DeviceIdentity      `json:"device"`
	Inventory     *InventoryPayload   `json:"inventory,omitempty"`
	Measurements  *MeasurementPayload `json:"measurements,omitempty"`
	Diagnostics   *DiagnosticsPayload `json:"diagnostics,omitempty"`
}

type AgentIdentity struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	InstanceID string `json:"instance_id"`
	Platform   string `json:"platform"`
	Arch       string `json:"arch"`
}

type DeviceIdentity struct {
	ID       string `json:"id"`
	IDSource string `json:"id_source"`
	Hostname string `json:"hostname"`
	BootID   string `json:"boot_id,omitempty"`
	OS       OSInfo `json:"os"`
}

type InventoryPayload struct {
	System            SystemHardware              `json:"system"`
	CPU               CPUInventory                `json:"cpu"`
	Memory            MemoryInventory             `json:"memory"`
	GPUs              []GPUInventory              `json:"gpus,omitempty"`
	Disks             []DiskInventory             `json:"disks,omitempty"`
	NetworkInterfaces []NetworkInterfaceInventory `json:"network_interfaces,omitempty"`
}

type CPUInventory struct {
	ID       string `json:"id"`
	IDSource string `json:"id_source"`
	CPUHardware
}

type MemoryInventory struct {
	TotalBytes uint64                  `json:"total_bytes"`
	Modules    []MemoryModuleInventory `json:"modules,omitempty"`
}

type MemoryModuleInventory struct {
	ID       string `json:"id"`
	IDSource string `json:"id_source"`
	MemoryModule
}

type GPUInventory struct {
	ID       string `json:"id"`
	IDSource string `json:"id_source"`
	GPUHardware
}

type DiskInventory struct {
	ID            string `json:"id"`
	IDSource      string `json:"id_source"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Model         string `json:"model,omitempty"`
	Serial        string `json:"serial,omitempty"`
	Firmware      string `json:"firmware,omitempty"`
	WWN           string `json:"wwn,omitempty"`
	Vendor        string `json:"vendor,omitempty"`
	Transport     string `json:"transport,omitempty"`
	Kind          string `json:"kind"`
	CapacityBytes uint64 `json:"capacity_bytes"`
}

type NetworkInterfaceInventory struct {
	ID        string `json:"id"`
	IDSource  string `json:"id_source"`
	Interface string `json:"interface"`
	MAC       string `json:"mac,omitempty"`
}

type MeasurementPayload struct {
	Uptime      *UptimeInfo             `json:"uptime,omitempty"`
	CPU         *CPUInfo                `json:"cpu,omitempty"`
	Memory      *MemoryMeasurement      `json:"memory,omitempty"`
	Filesystems []FilesystemMeasurement `json:"filesystems,omitempty"`
	DiskIO      []DiskIOMeasurement     `json:"disk_io,omitempty"`
	Network     []NetworkMeasurement    `json:"network,omitempty"`
	Disks       []DiskMeasurement       `json:"disks,omitempty"`
}

type MemoryMeasurement struct {
	TotalBytes     uint64  `json:"total_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	FreeBytes      *uint64 `json:"free_bytes,omitempty"`
	UsedBytes      uint64  `json:"used_bytes"`
	UsedPercent    float64 `json:"used_percent"`
	CachedBytes    *uint64 `json:"cached_bytes,omitempty"`
	BuffersBytes   *uint64 `json:"buffers_bytes,omitempty"`
	SwapTotalBytes uint64  `json:"swap_total_bytes"`
	SwapFreeBytes  *uint64 `json:"swap_free_bytes,omitempty"`
	SwapUsedBytes  uint64  `json:"swap_used_bytes"`
	SwapUsedPct    float64 `json:"swap_used_percent"`
}

type FilesystemMeasurement struct {
	ID             string  `json:"id"`
	IDSource       string  `json:"id_source"`
	UUID           string  `json:"uuid,omitempty"`
	Device         string  `json:"device"`
	Mountpoint     string  `json:"mountpoint"`
	FSType         string  `json:"fs_type"`
	TotalBytes     uint64  `json:"total_bytes"`
	UsedBytes      uint64  `json:"used_bytes"`
	FreeBytes      *uint64 `json:"free_bytes,omitempty"`
	AvailableBytes uint64  `json:"available_bytes"`
	UsedPercent    float64 `json:"used_percent"`
}

type DiskIOMeasurement struct {
	DiskID           string  `json:"disk_id,omitempty"`
	Name             string  `json:"name"`
	ReadBytes        uint64  `json:"read_bytes"`
	WriteBytes       uint64  `json:"write_bytes"`
	Reads            *uint64 `json:"reads_completed,omitempty"`
	Writes           *uint64 `json:"writes_completed,omitempty"`
	ReadTimeMS       *uint64 `json:"read_time_ms,omitempty"`
	WriteTimeMS      *uint64 `json:"write_time_ms,omitempty"`
	IOInProgress     *uint64 `json:"io_in_progress,omitempty"`
	IOTimeMS         uint64  `json:"io_time_ms"`
	WeightedIOTimeMS *uint64 `json:"weighted_io_time_ms,omitempty"`
}

type NetworkMeasurement struct {
	InterfaceID string  `json:"interface_id"`
	Interface   string  `json:"interface"`
	State       string  `json:"state,omitempty"`
	Carrier     *bool   `json:"carrier,omitempty"`
	SpeedMbps   *uint64 `json:"speed_mbps,omitempty"`
	MTU         *uint64 `json:"mtu,omitempty"`
	RXBytes     uint64  `json:"rx_bytes"`
	TXBytes     uint64  `json:"tx_bytes"`
	RXPackets   *uint64 `json:"rx_packets,omitempty"`
	TXPackets   *uint64 `json:"tx_packets,omitempty"`
	RXErrors    uint64  `json:"rx_errors"`
	TXErrors    uint64  `json:"tx_errors"`
	RXDropped   uint64  `json:"rx_dropped"`
	TXDropped   uint64  `json:"tx_dropped"`
}

type DiskMeasurement struct {
	DiskID                  string           `json:"disk_id"`
	SMARTAvailable          bool             `json:"smart_available"`
	SMARTEnabled            *bool            `json:"smart_enabled,omitempty"`
	SMARTPassed             *bool            `json:"smart_passed,omitempty"`
	TemperatureC            *float64         `json:"temperature_c,omitempty"`
	PowerOnHours            *uint64          `json:"power_on_hours,omitempty"`
	PowerCycles             *uint64          `json:"power_cycles,omitempty"`
	PercentageUsed          *float64         `json:"percentage_used,omitempty"`
	AvailableSparePct       *float64         `json:"available_spare_percent,omitempty"`
	AvailableSpareThreshold *float64         `json:"available_spare_threshold_percent,omitempty"`
	UnsafeShutdowns         *uint64          `json:"unsafe_shutdowns,omitempty"`
	MediaErrors             *uint64          `json:"media_errors,omitempty"`
	CriticalWarning         *uint64          `json:"critical_warning,omitempty"`
	ErrorLogEntries         *uint64          `json:"error_log_entries,omitempty"`
	WarningTempTimeMin      *uint64          `json:"warning_temperature_time_minutes,omitempty"`
	CriticalTempTimeMin     *uint64          `json:"critical_temperature_time_minutes,omitempty"`
	NVMeTemperatureSensors  []float64        `json:"nvme_temperature_sensors_c,omitempty"`
	DataUnitsRead           *uint64          `json:"data_units_read,omitempty"`
	DataUnitsWritten        *uint64          `json:"data_units_written,omitempty"`
	HostReadCommands        *uint64          `json:"host_read_commands,omitempty"`
	HostWriteCommands       *uint64          `json:"host_write_commands,omitempty"`
	ControllerBusyTimeMin   *uint64          `json:"controller_busy_time_minutes,omitempty"`
	ReallocatedSectors      *uint64          `json:"reallocated_sectors,omitempty"`
	ReallocationEvents      *uint64          `json:"reallocation_events,omitempty"`
	ReportedUncorrectable   *uint64          `json:"reported_uncorrectable,omitempty"`
	CommandTimeouts         *uint64          `json:"command_timeouts,omitempty"`
	PendingSectors          *uint64          `json:"pending_sectors,omitempty"`
	OfflineUncorrectable    *uint64          `json:"offline_uncorrectable,omitempty"`
	UDMACRCErrors           *uint64          `json:"udma_crc_errors,omitempty"`
	SMARTAttributes         []SMARTAttribute `json:"smart_attributes,omitempty"`
	StorageTotalBytes       *uint64          `json:"storage_total_bytes,omitempty"`
	StorageUsedBytes        *uint64          `json:"storage_used_bytes,omitempty"`
	StorageFreeBytes        *uint64          `json:"storage_free_bytes,omitempty"`
	StorageUsedPercent      *float64         `json:"storage_used_percent,omitempty"`
	SMARTExitStatus         *int             `json:"smartctl_exit_status,omitempty"`
	SMARTTechnicalNotes     []string         `json:"smart_technical_notes,omitempty"`
	SMARTError              string           `json:"smart_error,omitempty"`
}

type DiagnosticsPayload struct {
	Notes         []string        `json:"notes,omitempty"`
	JournalEvents *[]JournalEvent `json:"journal_events,omitempty"`
}

type JournalEvent struct {
	ID           string    `json:"id"`
	Timestamp    time.Time `json:"timestamp"`
	Source       string    `json:"source"`
	EventType    string    `json:"event_type,omitempty"`
	Unit         string    `json:"unit,omitempty"`
	Priority     int       `json:"priority"`
	PriorityName string    `json:"priority_name"`
	Identifier   string    `json:"identifier,omitempty"`
	Transport    string    `json:"transport,omitempty"`
	Message      string    `json:"message"`
	Truncated    bool      `json:"truncated,omitempty"`
}

type OSInfo struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	PrettyName string `json:"pretty_name"`
	Kernel     string `json:"kernel"`
	Arch       string `json:"arch"`
}

type HardwareInfo struct {
	System SystemHardware `json:"system"`
	CPU    CPUHardware    `json:"cpu"`
	Memory MemoryHardware `json:"memory"`
	GPUs   []GPUHardware  `json:"gpus,omitempty"`
	Notes  []string       `json:"notes,omitempty"`
}

type SystemHardware struct {
	Vendor      string `json:"vendor,omitempty"`
	Product     string `json:"product,omitempty"`
	Version     string `json:"version,omitempty"`
	BoardVendor string `json:"board_vendor,omitempty"`
	BoardName   string `json:"board_name,omitempty"`
	BIOSVendor  string `json:"bios_vendor,omitempty"`
	BIOSVersion string `json:"bios_version,omitempty"`
	BIOSDate    string `json:"bios_date,omitempty"`
}

type CPUHardware struct {
	Model          string  `json:"model,omitempty"`
	Vendor         string  `json:"vendor,omitempty"`
	Architecture   string  `json:"architecture,omitempty"`
	Sockets        int     `json:"sockets,omitempty"`
	PhysicalCores  int     `json:"physical_cores,omitempty"`
	LogicalCPUs    int     `json:"logical_cpus,omitempty"`
	ThreadsPerCore int     `json:"threads_per_core,omitempty"`
	Virtualization string  `json:"virtualization,omitempty"`
	MaxMHz         float64 `json:"max_mhz,omitempty"`
}

type MemoryHardware struct {
	TotalBytes uint64         `json:"total_bytes"`
	Modules    []MemoryModule `json:"modules,omitempty"`
}

type MemoryModule struct {
	Locator         string `json:"locator,omitempty"`
	BankLocator     string `json:"bank_locator,omitempty"`
	Size            string `json:"size,omitempty"`
	Type            string `json:"type,omitempty"`
	Speed           string `json:"speed,omitempty"`
	ConfiguredSpeed string `json:"configured_speed,omitempty"`
	Manufacturer    string `json:"manufacturer,omitempty"`
	PartNumber      string `json:"part_number,omitempty"`
}

type GPUHardware struct {
	Address     string `json:"address,omitempty"`
	Description string `json:"description"`
	Driver      string `json:"driver,omitempty"`
}

type UptimeInfo struct {
	Seconds uint64 `json:"seconds"`
	Human   string `json:"human"`
}

type TemperatureSensor struct {
	Type         string  `json:"type"`
	Source       string  `json:"source"`
	Label        string  `json:"label,omitempty"`
	TemperatureC float64 `json:"temperature_c"`
}

type CPUInfo struct {
	UsagePercent       float64             `json:"usage_percent"`
	Load1              float64             `json:"load_1m"`
	Load5              float64             `json:"load_5m"`
	Load15             float64             `json:"load_15m"`
	Cores              int                 `json:"logical_cpus"`
	FrequencyMHz       *float64            `json:"frequency_mhz,omitempty"`
	TemperatureC       *float64            `json:"temperature_c,omitempty"`
	TemperatureSource  string              `json:"temperature_source,omitempty"`
	TemperatureLabel   string              `json:"temperature_label,omitempty"`
	TemperatureSensors []TemperatureSensor `json:"temperature_sensors,omitempty"`
}

type MemoryInfo struct {
	TotalBytes     uint64  `json:"total_bytes"`
	AvailableBytes uint64  `json:"available_bytes"`
	FreeBytes      uint64  `json:"free_bytes,omitempty"`
	UsedBytes      uint64  `json:"used_bytes"`
	UsedPercent    float64 `json:"used_percent"`
	CachedBytes    uint64  `json:"cached_bytes,omitempty"`
	BuffersBytes   uint64  `json:"buffers_bytes,omitempty"`
	SwapTotalBytes uint64  `json:"swap_total_bytes"`
	SwapFreeBytes  uint64  `json:"swap_free_bytes,omitempty"`
	SwapUsedBytes  uint64  `json:"swap_used_bytes"`
	SwapUsedPct    float64 `json:"swap_used_percent"`
}

type Filesystem struct {
	Device         string  `json:"device"`
	Mountpoint     string  `json:"mountpoint"`
	FSType         string  `json:"fs_type"`
	TotalBytes     uint64  `json:"total_bytes"`
	UsedBytes      uint64  `json:"used_bytes"`
	FreeBytes      uint64  `json:"free_bytes,omitempty"`
	AvailableBytes uint64  `json:"available_bytes"`
	UsedPercent    float64 `json:"used_percent"`
}

type SMARTAttribute struct {
	ID         uint64  `json:"id"`
	Name       string  `json:"name,omitempty"`
	Value      *uint64 `json:"value,omitempty"`
	Worst      *uint64 `json:"worst,omitempty"`
	Threshold  *uint64 `json:"threshold,omitempty"`
	WhenFailed string  `json:"when_failed,omitempty"`
	Flags      string  `json:"flags,omitempty"`
	RawValue   *uint64 `json:"raw_value,omitempty"`
	RawString  string  `json:"raw_string,omitempty"`
}

type Disk struct {
	Name                    string           `json:"name"`
	Path                    string           `json:"path"`
	Model                   string           `json:"model,omitempty"`
	Serial                  string           `json:"serial,omitempty"`
	Firmware                string           `json:"firmware,omitempty"`
	WWN                     string           `json:"wwn,omitempty"`
	Vendor                  string           `json:"vendor,omitempty"`
	Transport               string           `json:"transport,omitempty"`
	Kind                    string           `json:"kind"`
	CapacityBytes           uint64           `json:"capacity_bytes"`
	Mountpoints             []string         `json:"mountpoints,omitempty"`
	SMARTAvailable          bool             `json:"smart_available"`
	SMARTEnabled            *bool            `json:"smart_enabled,omitempty"`
	SMARTPassed             *bool            `json:"smart_passed,omitempty"`
	TemperatureC            *float64         `json:"temperature_c,omitempty"`
	PowerOnHours            *uint64          `json:"power_on_hours,omitempty"`
	PowerCycles             *uint64          `json:"power_cycles,omitempty"`
	PercentageUsed          *float64         `json:"percentage_used,omitempty"`
	AvailableSparePct       *float64         `json:"available_spare_percent,omitempty"`
	AvailableSpareThreshold *float64         `json:"available_spare_threshold_percent,omitempty"`
	UnsafeShutdowns         *uint64          `json:"unsafe_shutdowns,omitempty"`
	MediaErrors             *uint64          `json:"media_errors,omitempty"`
	CriticalWarning         *uint64          `json:"critical_warning,omitempty"`
	ErrorLogEntries         *uint64          `json:"error_log_entries,omitempty"`
	WarningTempTimeMin      *uint64          `json:"warning_temperature_time_minutes,omitempty"`
	CriticalTempTimeMin     *uint64          `json:"critical_temperature_time_minutes,omitempty"`
	NVMeTemperatureSensors  []float64        `json:"nvme_temperature_sensors_c,omitempty"`
	DataUnitsRead           *uint64          `json:"data_units_read,omitempty"`
	DataUnitsWritten        *uint64          `json:"data_units_written,omitempty"`
	HostReadCommands        *uint64          `json:"host_read_commands,omitempty"`
	HostWriteCommands       *uint64          `json:"host_write_commands,omitempty"`
	ControllerBusyTimeMin   *uint64          `json:"controller_busy_time_minutes,omitempty"`
	ReallocatedSectors      *uint64          `json:"reallocated_sectors,omitempty"`
	ReallocationEvents      *uint64          `json:"reallocation_events,omitempty"`
	ReportedUncorrectable   *uint64          `json:"reported_uncorrectable,omitempty"`
	CommandTimeouts         *uint64          `json:"command_timeouts,omitempty"`
	PendingSectors          *uint64          `json:"pending_sectors,omitempty"`
	OfflineUncorrectable    *uint64          `json:"offline_uncorrectable,omitempty"`
	UDMACRCErrors           *uint64          `json:"udma_crc_errors,omitempty"`
	SMARTAttributes         []SMARTAttribute `json:"smart_attributes,omitempty"`
	StorageTotalBytes       *uint64          `json:"storage_total_bytes,omitempty"`
	StorageUsedBytes        *uint64          `json:"storage_used_bytes,omitempty"`
	StorageFreeBytes        *uint64          `json:"storage_free_bytes,omitempty"`
	StorageUsedPercent      *float64         `json:"storage_used_percent,omitempty"`
	SMARTExitStatus         *int             `json:"smartctl_exit_status,omitempty"`
	SMARTTechnicalNotes     []string         `json:"smart_technical_notes,omitempty"`
	SMARTError              string           `json:"smart_error,omitempty"`
}

type FastSnapshot struct {
	Version       string           `json:"agent_version"`
	Timestamp     time.Time        `json:"timestamp"`
	Mode          string           `json:"mode,omitempty"`
	DetailLevel   string           `json:"detail_level,omitempty"`
	Hostname      string           `json:"hostname"`
	Uptime        UptimeInfo       `json:"uptime"`
	CPU           CPUInfo          `json:"cpu"`
	Memory        MemoryInfo       `json:"memory"`
	Filesystems   []Filesystem     `json:"filesystems"`
	DiskIO        []DiskIOCounter  `json:"disk_io"`
	Network       []NetworkCounter `json:"network"`
	JournalEvents []JournalEvent   `json:"journal_events,omitempty"`
	JournalError  string           `json:"journal_error,omitempty"`
}

type DiskIOCounter struct {
	Name             string `json:"name"`
	ReadBytes        uint64 `json:"read_bytes"`
	WriteBytes       uint64 `json:"write_bytes"`
	Reads            uint64 `json:"reads_completed,omitempty"`
	Writes           uint64 `json:"writes_completed,omitempty"`
	ReadTimeMS       uint64 `json:"read_time_ms,omitempty"`
	WriteTimeMS      uint64 `json:"write_time_ms,omitempty"`
	IOInProgress     uint64 `json:"io_in_progress,omitempty"`
	IOTimeMS         uint64 `json:"io_time_ms"`
	WeightedIOTimeMS uint64 `json:"weighted_io_time_ms,omitempty"`
}

type NetworkCounter struct {
	Interface string  `json:"interface"`
	MAC       string  `json:"mac,omitempty"`
	State     string  `json:"state,omitempty"`
	Carrier   *bool   `json:"carrier,omitempty"`
	SpeedMbps *uint64 `json:"speed_mbps,omitempty"`
	MTU       *uint64 `json:"mtu,omitempty"`
	RXBytes   uint64  `json:"rx_bytes"`
	TXBytes   uint64  `json:"tx_bytes"`
	RXPackets uint64  `json:"rx_packets"`
	TXPackets uint64  `json:"tx_packets"`
	RXErrors  uint64  `json:"rx_errors"`
	TXErrors  uint64  `json:"tx_errors"`
	RXDropped uint64  `json:"rx_dropped"`
	TXDropped uint64  `json:"tx_dropped"`
}

type lsblkOutput struct {
	Blockdevices []lsblkDevice `json:"blockdevices"`
}

type lsblkDevice struct {
	Name        string        `json:"name"`
	Path        string        `json:"path"`
	Type        string        `json:"type"`
	FSType      *string       `json:"fstype"`
	Size        json.Number   `json:"size"`
	Mountpoints []*string     `json:"mountpoints"`
	Model       *string       `json:"model"`
	Serial      *string       `json:"serial"`
	Rota        *bool         `json:"rota"`
	Tran        *string       `json:"tran"`
	Vendor      *string       `json:"vendor"`
	WWN         *string       `json:"wwn"`
	Children    []lsblkDevice `json:"children"`
}

type cpuTimes struct{ total, idle uint64 }

func main() {
	jsonOut := flag.Bool("json", false, "Vollständigen manuellen Snapshot im stabilen WS.ITTC-Schema ausgeben")
	jsonSystem := flag.Bool("json-system", false, "Systemmessung im aktuell aktiven Betriebsmodus als WS.ITTC-JSON ausgeben")
	jsonDisk := flag.Bool("json-disk", false, "Datenträgermessung im aktuell aktiven Betriebsmodus als WS.ITTC-JSON ausgeben")
	jsonInventory := flag.Bool("json-inventory", false, "Hardware-Inventar als WS.ITTC-JSON ausgeben")
	legacyJSON := flag.Bool("legacy-json", false, "Kompatibilitätsausgabe im bisherigen 1.0.8-JSON-Format")
	recordLegacy := flag.Bool("record", false, "Kompatibilitätsalias für --record-health")
	recordFast := flag.Bool("record-fast", false, "Systemmessung manuell in die lokale Historie schreiben")
	recordHealth := flag.Bool("record-health", false, "SMART/NVMe-Rohdaten-Snapshot manuell in die lokale Historie schreiben")
	runScheduledFlag := flag.Bool("run-scheduled", false, "Fällige Messungen gemäß Konfiguration ausführen")
	history24 := flag.Bool("history-24h", false, "24h-Rohwerte zusammenfassen")
	historyDir := flag.String("history-dir", defaultHistoryDir(), "Verzeichnis für lokale Historie")
	outboxDir := flag.String("outbox-dir", defaultOutboxDir(), "Verzeichnis für noch nicht bestätigte WS.ITTC-Nachrichten")
	configPath := flag.String("config", defaultConfigPath(), "Pfad zur Agent-Konfiguration")
	stateDir := flag.String("state-dir", defaultStateDir(), "Verzeichnis für temporären Agent-Zustand")
	outboxStatus := flag.Bool("outbox-status", false, "Status der lokalen WS.ITTC-Outbox anzeigen")
	syncNow := flag.Bool("sync-now", false, "Gepufferte Nachrichten jetzt an WS.ITTC übertragen")
	queueInventory := flag.Bool("queue-inventory", false, "Aktuelles Inventar als WS.ITTC-Nachricht in die Outbox legen")
	maintenance := flag.String("maintenance", "", "Temporären Wartungsmodus aktivieren, z. B. 2h oder default")
	maintenanceOff := flag.Bool("maintenance-off", false, "Wartungsmodus vorzeitig beenden")
	scheduleStatus := flag.Bool("schedule-status", false, "Aktive Intervalle und Wartungsmodus anzeigen")
	policyStatus := flag.Bool("policy-status", false, "Status der zentral verwalteten Policy anzeigen")
	showVersion := flag.Bool("version", false, "Version anzeigen")
	doctor := flag.Bool("doctor", false, "Installation, Konfiguration und Voraussetzungen des Agents prüfen")
	checkConfig := flag.Bool("check-config", false, "Agent-Konfiguration validieren")
	technical := flag.Bool("technical", false, "Technische SMART-/Abfragedetails zusätzlich anzeigen")
	identity := flag.Bool("identity", false, "Stabile WS.ITTC-Geräte- und Hardware-IDs anzeigen")
	flag.Parse()

	jsonModes := 0
	for _, selected := range []bool{*jsonOut, *jsonSystem, *jsonDisk, *jsonInventory, *legacyJSON} {
		if selected {
			jsonModes++
		}
	}
	if jsonModes > 1 {
		fmt.Fprintln(os.Stderr, "Bitte nur eine JSON-Ausgabeoption gleichzeitig verwenden")
		os.Exit(2)
	}

	if *showVersion {
		fmt.Printf("WS.ITTC Linux Agent %s\n", version)
		return
	}

	if *checkConfig {
		if _, err := os.Stat(*configPath); err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration nicht lesbar:", err)
			os.Exit(1)
		}
		cfg, err := loadAgentConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
			os.Exit(1)
		}
		fmt.Printf("Konfiguration OK: %s | System %s | Datenträger %s | Transport %s\n", *configPath, cfg.SystemInterval, cfg.DiskInterval, map[bool]string{true: "aktiv", false: "deaktiviert"}[cfg.TransportEnabled])
		return
	}

	if *doctor {
		if printDoctor(*configPath, *historyDir, *outboxDir, *stateDir) > 0 {
			os.Exit(1)
		}
		return
	}

	if *outboxStatus {
		if err := printOutboxStatus(*outboxDir); err != nil {
			fmt.Fprintln(os.Stderr, "Outbox-Status konnte nicht gelesen werden:", err)
			os.Exit(1)
		}
		return
	}

	if *policyStatus {
		printPolicyStatus(*stateDir)
		return
	}

	if *queueInventory {
		snap := collectSnapshot()
		mode, _ := activeMeasurementMode(*stateDir, time.Now())
		payload := buildInventoryMessage(snap, mode)
		if _, err := enqueuePayload(*outboxDir, payload); err != nil {
			fmt.Fprintln(os.Stderr, "Inventar konnte nicht gepuffert werden:", err)
			os.Exit(1)
		}
		fmt.Printf("Inventar gepuffert: %s\n", payload.MessageID)
		return
	}

	if *syncNow {
		cfg, err := loadAgentConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
			os.Exit(1)
		}
		result, err := syncOutboxWithPolicy(cfg, *outboxDir, *stateDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "WS.ITTC-Synchronisierung fehlgeschlagen:", err)
			os.Exit(1)
		}
		fmt.Printf("WS.ITTC-Synchronisierung: %d übertragen | %d quarantänisiert | %d verbleibend\n", result.Sent, result.Quarantined, result.Remaining)
		return
	}

	if *maintenance != "" && *maintenanceOff {
		fmt.Fprintln(os.Stderr, "--maintenance und --maintenance-off können nicht gleichzeitig verwendet werden")
		os.Exit(2)
	}

	if *maintenance != "" {
		cfg, err := loadAgentConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
			os.Exit(1)
		}
		cfg, _, _ = effectiveAgentConfig(cfg, *stateDir)
		duration, err := maintenanceDuration(*maintenance, cfg)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Wartungsmodus konnte nicht aktiviert werden:", err)
			os.Exit(1)
		}
		state := MaintenanceState{StartedAt: time.Now(), Until: time.Now().Add(duration)}
		if err := saveMaintenanceState(*stateDir, state); err != nil {
			fmt.Fprintln(os.Stderr, "Wartungsmodus konnte nicht gespeichert werden:", err)
			os.Exit(1)
		}
		message := fmt.Sprintf("Wartungsmodus aktiviert bis %s | System %s | Datenträger %s", state.Until.Format("02.01.2006 15:04:05"), cfg.MaintenanceSystemInterval, cfg.MaintenanceDiskInterval)
		fmt.Println(message)
		if err := writeAgentJournalEvent(message); err != nil {
			fmt.Fprintln(os.Stderr, "Technischer Hinweis: Wartungsaktivierung konnte nicht ins Journal geschrieben werden:", err)
		}
		return
	}

	if *maintenanceOff {
		cfg, err := loadAgentConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
			os.Exit(1)
		}
		cfg, _, _ = effectiveAgentConfig(cfg, *stateDir)
		if err := clearMaintenanceState(*stateDir); err != nil {
			fmt.Fprintln(os.Stderr, "Wartungsmodus konnte nicht beendet werden:", err)
			os.Exit(1)
		}
		message := fmt.Sprintf("Wartungsmodus manuell beendet; Normalbetrieb wieder aktiv | System %s | Datenträger %s", cfg.SystemInterval, cfg.DiskInterval)
		fmt.Println(message)
		if err := writeAgentJournalEvent(message); err != nil {
			fmt.Fprintln(os.Stderr, "Technischer Hinweis: Wartungsende konnte nicht ins Journal geschrieben werden:", err)
		}
		return
	}

	if *scheduleStatus {
		cfg, err := loadAgentConfig(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
			os.Exit(1)
		}
		effective, source, policyErr := effectiveAgentConfig(cfg, *stateDir)
		if policyErr != nil {
			fmt.Fprintln(os.Stderr, "Managed Policy ungültig; lokale Konfiguration aktiv:", policyErr)
		}
		printScheduleStatus(effective, *stateDir, source)
		return
	}

	if *runScheduledFlag {
		if err := runScheduled(*configPath, *historyDir, *outboxDir, *stateDir, time.Now()); err != nil {
			fmt.Fprintln(os.Stderr, "Scheduler fehlgeschlagen:", err)
			os.Exit(1)
		}
		return
	}

	if *history24 {
		if err := printHistorySummary(*historyDir); err != nil {
			fmt.Fprintln(os.Stderr, "Historienanalyse fehlgeschlagen:", err)
			os.Exit(1)
		}
		return
	}

	if *jsonSystem {
		now := time.Now()
		mode, detailed := activeMeasurementMode(*stateDir, now)
		fast := collectFastSnapshot()
		if detailed {
			cfg, err := loadAgentConfig(*configPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
				os.Exit(1)
			}
			attachJournalDiagnostics(&fast, now.Add(-cfg.JournalLookback), cfg.JournalMaxEvents)
		}
		disks := readDiskInventory()
		payload := buildSystemMeasurementMessage(fast, readOSInfo(), disks, mode, detailed)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}

	if *jsonDisk {
		mode, detailed := activeMeasurementMode(*stateDir, time.Now())
		snap := collectDiskSnapshot()
		payload := buildDiskMeasurementMessage(snap, mode, detailed)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}

	if *jsonInventory {
		mode, _ := activeMeasurementMode(*stateDir, time.Now())
		snap := collectSnapshot()
		payload := buildInventoryMessage(snap, mode)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}

	if *recordFast {
		now := time.Now()
		mode, detailed := activeMeasurementMode(*stateDir, now)
		fast := collectFastSnapshot()
		if detailed {
			cfg, err := loadAgentConfig(*configPath)
			if err != nil {
				fmt.Fprintln(os.Stderr, "Konfiguration ungültig:", err)
				os.Exit(1)
			}
			attachJournalDiagnostics(&fast, now.Add(-cfg.JournalLookback), cfg.JournalMaxEvents)
		}
		fast = prepareFastForMode(fast, mode, detailed)
		if err := appendFastHistory(*historyDir, fast); err != nil {
			fmt.Fprintln(os.Stderr, "Systemhistorie konnte nicht geschrieben werden:", err)
			os.Exit(1)
		}
		if *jsonOut || *legacyJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(fast)
		} else {
			fmt.Printf("Systemmessung gespeichert: %s\n", filepath.Join(*historyDir, fmt.Sprintf("fast-%s.jsonl", fast.Timestamp.Format("2006-01-02"))))
		}
		return
	}

	snap := collectSnapshot()

	if *identity {
		printIdentitySummary(buildWSITTCPayload(snap))
		return
	}

	if *recordHealth || *recordLegacy {
		mode, detailed := activeMeasurementMode(*stateDir, time.Now())
		snap = prepareHealthForMode(snap, mode, detailed)
		if err := appendHealthHistory(*historyDir, snap); err != nil {
			fmt.Fprintln(os.Stderr, "Datenträgerhistorie konnte nicht geschrieben werden:", err)
			os.Exit(1)
		}
		if !*jsonOut && !*legacyJSON {
			fmt.Printf("SMART/NVMe-Rohdaten-Snapshot gespeichert: %s\n", filepath.Join(*historyDir, fmt.Sprintf("health-%s.jsonl", snap.Timestamp.Format("2006-01-02"))))
			return
		}
	}

	if *jsonOut {
		mode, _ := activeMeasurementMode(*stateDir, time.Now())
		payload := buildFullSnapshotPayload(snap, mode, true)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(payload)
		return
	}
	if *legacyJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(snap)
		return
	}
	printHuman(snap, *technical)
}

type AgentConfig struct {
	SystemInterval             time.Duration
	DiskInterval               time.Duration
	MaintenanceSystemInterval  time.Duration
	MaintenanceDiskInterval    time.Duration
	MaintenanceDefaultDuration time.Duration
	JournalLookback            time.Duration
	JournalMaxEvents           int
	TransportEnabled           bool
	TransportEndpoint          string
	TransportTokenFile         string
	TransportTimeout           time.Duration
	TransportBatchSize         int
}

type MaintenanceState struct {
	StartedAt time.Time `json:"started_at"`
	Until     time.Time `json:"until"`
}

func stableID(prefix string, parts ...string) string {
	normalized := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			normalized = append(normalized, part)
		}
	}
	h := sha256.Sum256([]byte(strings.Join(normalized, "\x1f")))
	return prefix + "_" + hex.EncodeToString(h[:16])
}

func validIdentityValue(v string) bool {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" || v == "none" || v == "unknown" || v == "not specified" || v == "to be filled by o.e.m." {
		return false
	}
	compact := strings.NewReplacer("-", "", ":", "", "0x", "").Replace(v)
	if compact != "" && strings.Trim(compact, "0") == "" {
		return false
	}
	return true
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func deviceStableIdentity(snap Snapshot) (string, string) {
	if raw := readTrimmed("/sys/class/dmi/id/product_uuid"); validIdentityValue(raw) {
		return stableID("dev", "dmi_product_uuid", raw), "dmi_product_uuid"
	}
	if raw := readTrimmed("/etc/machine-id"); validIdentityValue(raw) {
		return stableID("dev", "machine_id", raw), "machine_id"
	}
	fallback := []string{snap.Hardware.System.Vendor, snap.Hardware.System.Product, snap.Hardware.System.Version, snap.Hardware.System.BoardVendor, snap.Hardware.System.BoardName, snap.Hostname}
	return stableID("dev", append([]string{"hardware_fallback"}, fallback...)...), "hardware_fallback"
}

func bootStableID() string {
	if raw := readTrimmed("/proc/sys/kernel/random/boot_id"); validIdentityValue(raw) {
		return stableID("boot", raw)
	}
	return ""
}

func diskStableIdentity(d Disk) (string, string) {
	// Keep the canonical disk ID stable across agent upgrades. Serial + model
	// is preferred because it was the identity source used by the first
	// v1.0.9 schema build. WWN remains an additional inventory identifier and
	// is only used as a fallback when no usable serial number is available.
	if validIdentityValue(d.Serial) {
		return stableID("disk", "serial", d.Serial, d.Model), "serial"
	}
	if validIdentityValue(d.WWN) {
		return stableID("disk", "wwn", d.WWN), "wwn"
	}
	if validIdentityValue(d.Model) {
		return stableID("disk", "model_capacity_path_fallback", d.Model, strconv.FormatUint(d.CapacityBytes, 10), d.Path), "model_capacity_path_fallback"
	}
	return stableID("disk", "kernel_path_fallback", d.Path), "kernel_path_fallback"
}

func networkStableIdentity(n NetworkCounter) (string, string) {
	if validIdentityValue(n.MAC) {
		return stableID("net", "mac", n.MAC), "mac"
	}
	return stableID("net", "interface_fallback", n.Interface), "interface_fallback"
}

func filesystemUUIDMap() map[string]string {
	out := map[string]string{}
	entries, err := os.ReadDir("/dev/disk/by-uuid")
	if err != nil {
		return out
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		link := filepath.Join("/dev/disk/by-uuid", entry.Name())
		target, err := filepath.EvalSymlinks(link)
		if err != nil {
			continue
		}
		out[target] = entry.Name()
	}
	return out
}

func filesystemIdentity(fs Filesystem, uuidMap map[string]string) (string, string, string) {
	canonical := fs.Device
	if resolved, err := filepath.EvalSymlinks(fs.Device); err == nil {
		canonical = resolved
	}
	if uuid := uuidMap[canonical]; validIdentityValue(uuid) {
		return stableID("fs", "uuid", uuid), "uuid", uuid
	}
	return stableID("fs", "mountpoint_fallback", fs.Mountpoint, fs.FSType), "mountpoint_fallback", ""
}

func payloadBase(snap Snapshot, messageType, mode string, detailed bool) WSITTCPayload {
	deviceID, deviceIDSource := deviceStableIdentity(snap)
	detail := "compact"
	if detailed {
		detail = "detailed"
	}
	return WSITTCPayload{
		SchemaVersion: schemaVersion,
		MessageType:   messageType,
		MessageID:     stableID("msg", deviceID, messageType, mode, snap.Timestamp.UTC().Format(time.RFC3339Nano)),
		CollectedAt:   snap.Timestamp,
		Mode:          mode,
		DetailLevel:   detail,
		Agent: AgentIdentity{
			Name:       "wsittc-linux-agent",
			Version:    version,
			InstanceID: stableID("agent", deviceID, "wsittc-linux-agent"),
			Platform:   "linux",
			Arch:       snap.OS.Arch,
		},
		Device: DeviceIdentity{ID: deviceID, IDSource: deviceIDSource, Hostname: snap.Hostname, BootID: bootStableID(), OS: snap.OS},
	}
}

func inventoryFromSnapshot(snap Snapshot) *InventoryPayload {
	inv := &InventoryPayload{
		System: snap.Hardware.System,
		CPU: CPUInventory{
			ID:          stableID("cpu", snap.Hardware.CPU.Vendor, snap.Hardware.CPU.Model, strconv.Itoa(snap.Hardware.CPU.Sockets), strconv.Itoa(snap.Hardware.CPU.PhysicalCores)),
			IDSource:    "cpu_signature",
			CPUHardware: snap.Hardware.CPU,
		},
		Memory: MemoryInventory{TotalBytes: snap.Hardware.Memory.TotalBytes},
	}
	for _, m := range snap.Hardware.Memory.Modules {
		id := stableID("mem", m.Locator, m.BankLocator, m.Manufacturer, m.PartNumber, m.Size)
		inv.Memory.Modules = append(inv.Memory.Modules, MemoryModuleInventory{ID: id, IDSource: "dmi_locator", MemoryModule: m})
	}
	for _, g := range snap.Hardware.GPUs {
		id := stableID("gpu", g.Address, g.Description)
		inv.GPUs = append(inv.GPUs, GPUInventory{ID: id, IDSource: "pci_address", GPUHardware: g})
	}
	for _, d := range snap.Disks {
		id, source := diskStableIdentity(d)
		inv.Disks = append(inv.Disks, DiskInventory{
			ID: id, IDSource: source, Name: d.Name, Path: d.Path, Model: d.Model, Serial: d.Serial, Firmware: d.Firmware,
			WWN: d.WWN, Vendor: d.Vendor, Transport: d.Transport, Kind: d.Kind, CapacityBytes: d.CapacityBytes,
		})
	}
	for _, n := range snap.Network {
		id, source := networkStableIdentity(n)
		inv.NetworkInterfaces = append(inv.NetworkInterfaces, NetworkInterfaceInventory{ID: id, IDSource: source, Interface: n.Interface, MAC: n.MAC})
	}
	return inv
}

func compactCPUInfo(in CPUInfo) CPUInfo {
	in.TemperatureSensors = nil
	return in
}

func compactMemoryInfo(in MemoryInfo) MemoryInfo {
	in.FreeBytes = 0
	in.CachedBytes = 0
	in.BuffersBytes = 0
	in.SwapFreeBytes = 0
	return in
}

func memoryMeasurement(in MemoryInfo, detailed bool) MemoryMeasurement {
	m := MemoryMeasurement{
		TotalBytes: in.TotalBytes, AvailableBytes: in.AvailableBytes, UsedBytes: in.UsedBytes, UsedPercent: in.UsedPercent,
		SwapTotalBytes: in.SwapTotalBytes, SwapUsedBytes: in.SwapUsedBytes, SwapUsedPct: in.SwapUsedPct,
	}
	if detailed {
		free, cached, buffers, swapFree := in.FreeBytes, in.CachedBytes, in.BuffersBytes, in.SwapFreeBytes
		m.FreeBytes = &free
		m.CachedBytes = &cached
		m.BuffersBytes = &buffers
		m.SwapFreeBytes = &swapFree
	}
	return m
}

func filesystemMeasurements(filesystems []Filesystem, detailed bool) []FilesystemMeasurement {
	uuidMap := filesystemUUIDMap()
	out := make([]FilesystemMeasurement, 0, len(filesystems))
	for _, fs := range filesystems {
		id, source, uuid := filesystemIdentity(fs, uuidMap)
		m := FilesystemMeasurement{
			ID: id, IDSource: source, UUID: uuid, Device: fs.Device, Mountpoint: fs.Mountpoint, FSType: fs.FSType,
			TotalBytes: fs.TotalBytes, UsedBytes: fs.UsedBytes, AvailableBytes: fs.AvailableBytes, UsedPercent: fs.UsedPercent,
		}
		if detailed {
			free := fs.FreeBytes
			m.FreeBytes = &free
		}
		out = append(out, m)
	}
	return out
}

func diskIDMap(disks []Disk) map[string]string {
	out := map[string]string{}
	for _, d := range disks {
		id, _ := diskStableIdentity(d)
		out[d.Name] = id
	}
	return out
}

func diskIOMeasurements(counters []DiskIOCounter, disks []Disk, detailed bool) []DiskIOMeasurement {
	ids := diskIDMap(disks)
	out := make([]DiskIOMeasurement, 0, len(counters))
	for _, io := range counters {
		m := DiskIOMeasurement{DiskID: ids[io.Name], Name: io.Name, ReadBytes: io.ReadBytes, WriteBytes: io.WriteBytes, IOTimeMS: io.IOTimeMS}
		if detailed {
			reads, writes := io.Reads, io.Writes
			readTime, writeTime := io.ReadTimeMS, io.WriteTimeMS
			inProgress, weighted := io.IOInProgress, io.WeightedIOTimeMS
			m.Reads = &reads
			m.Writes = &writes
			m.ReadTimeMS = &readTime
			m.WriteTimeMS = &writeTime
			m.IOInProgress = &inProgress
			m.WeightedIOTimeMS = &weighted
		}
		out = append(out, m)
	}
	return out
}

func networkMeasurements(counters []NetworkCounter, detailed bool) []NetworkMeasurement {
	out := make([]NetworkMeasurement, 0, len(counters))
	for _, n := range counters {
		id, _ := networkStableIdentity(n)
		m := NetworkMeasurement{
			InterfaceID: id, Interface: n.Interface, State: n.State,
			RXBytes: n.RXBytes, TXBytes: n.TXBytes, RXErrors: n.RXErrors, TXErrors: n.TXErrors, RXDropped: n.RXDropped, TXDropped: n.TXDropped,
		}
		if detailed {
			m.Carrier = n.Carrier
			m.SpeedMbps = n.SpeedMbps
			m.MTU = n.MTU
			rxPackets, txPackets := n.RXPackets, n.TXPackets
			m.RXPackets = &rxPackets
			m.TXPackets = &txPackets
		}
		out = append(out, m)
	}
	return out
}

func diskMeasurementFromDisk(d Disk, detailed bool) DiskMeasurement {
	id, _ := diskStableIdentity(d)
	m := DiskMeasurement{
		DiskID: id, SMARTAvailable: d.SMARTAvailable, SMARTEnabled: d.SMARTEnabled, SMARTPassed: d.SMARTPassed,
		TemperatureC: d.TemperatureC, PowerOnHours: d.PowerOnHours, PowerCycles: d.PowerCycles, PercentageUsed: d.PercentageUsed,
		AvailableSparePct: d.AvailableSparePct, AvailableSpareThreshold: d.AvailableSpareThreshold, UnsafeShutdowns: d.UnsafeShutdowns,
		MediaErrors: d.MediaErrors, CriticalWarning: d.CriticalWarning, ErrorLogEntries: d.ErrorLogEntries,
		ReallocatedSectors: d.ReallocatedSectors, ReallocationEvents: d.ReallocationEvents, ReportedUncorrectable: d.ReportedUncorrectable,
		CommandTimeouts: d.CommandTimeouts, PendingSectors: d.PendingSectors, OfflineUncorrectable: d.OfflineUncorrectable, UDMACRCErrors: d.UDMACRCErrors,
		StorageTotalBytes: d.StorageTotalBytes, StorageUsedBytes: d.StorageUsedBytes, StorageFreeBytes: d.StorageFreeBytes,
		StorageUsedPercent: d.StorageUsedPercent, SMARTError: d.SMARTError,
	}
	if detailed {
		m.WarningTempTimeMin = d.WarningTempTimeMin
		m.CriticalTempTimeMin = d.CriticalTempTimeMin
		m.NVMeTemperatureSensors = d.NVMeTemperatureSensors
		m.DataUnitsRead = d.DataUnitsRead
		m.DataUnitsWritten = d.DataUnitsWritten
		m.HostReadCommands = d.HostReadCommands
		m.HostWriteCommands = d.HostWriteCommands
		m.ControllerBusyTimeMin = d.ControllerBusyTimeMin
		m.SMARTAttributes = d.SMARTAttributes
		m.SMARTExitStatus = d.SMARTExitStatus
		m.SMARTTechnicalNotes = d.SMARTTechnicalNotes
	}
	return m
}

func systemMeasurementsFromFast(fast FastSnapshot, disks []Disk, detailed bool) *MeasurementPayload {
	cpu := fast.CPU
	if !detailed {
		cpu = compactCPUInfo(cpu)
	}
	memory := memoryMeasurement(fast.Memory, detailed)
	uptime := fast.Uptime
	return &MeasurementPayload{
		Uptime:      &uptime,
		CPU:         &cpu,
		Memory:      &memory,
		Filesystems: filesystemMeasurements(fast.Filesystems, detailed),
		DiskIO:      diskIOMeasurements(fast.DiskIO, disks, detailed),
		Network:     networkMeasurements(fast.Network, detailed),
	}
}

func diskMeasurementsFromDisks(disks []Disk, detailed bool) *MeasurementPayload {
	m := &MeasurementPayload{}
	for _, d := range disks {
		m.Disks = append(m.Disks, diskMeasurementFromDisk(d, detailed))
	}
	return m
}

func addDiagnostics(payload *WSITTCPayload, notes ...string) {
	seen := map[string]bool{}
	for _, note := range notes {
		note = strings.TrimSpace(note)
		if note == "" || seen[note] {
			continue
		}
		seen[note] = true
		if payload.Diagnostics == nil {
			payload.Diagnostics = &DiagnosticsPayload{}
		}
		payload.Diagnostics.Notes = append(payload.Diagnostics.Notes, note)
	}
}

func addJournalEvents(payload *WSITTCPayload, events []JournalEvent) {
	if payload.Diagnostics == nil {
		payload.Diagnostics = &DiagnosticsPayload{}
	}
	if payload.Diagnostics.JournalEvents == nil {
		empty := []JournalEvent{}
		payload.Diagnostics.JournalEvents = &empty
	}
	*payload.Diagnostics.JournalEvents = append(*payload.Diagnostics.JournalEvents, events...)
}

func buildFullSnapshotPayload(snap Snapshot, mode string, detailed bool) WSITTCPayload {
	payload := payloadBase(snap, "full_snapshot", mode, detailed)
	payload.Inventory = inventoryFromSnapshot(snap)
	fast := FastSnapshot{Timestamp: snap.Timestamp, Hostname: snap.Hostname, Uptime: snap.Uptime, CPU: snap.CPU, Memory: snap.Memory, Filesystems: snap.Filesystems, DiskIO: snap.DiskIO, Network: snap.Network}
	payload.Measurements = systemMeasurementsFromFast(fast, snap.Disks, detailed)
	payload.Measurements.Disks = diskMeasurementsFromDisks(snap.Disks, detailed).Disks
	addDiagnostics(&payload, append(append([]string{}, snap.Notes...), snap.Hardware.Notes...)...)
	return payload
}

func buildWSITTCPayload(snap Snapshot) WSITTCPayload {
	return buildFullSnapshotPayload(snap, "normal", true)
}

func buildInventoryMessage(snap Snapshot, mode string) WSITTCPayload {
	payload := payloadBase(snap, "inventory", mode, true)
	payload.Inventory = inventoryFromSnapshot(snap)
	addDiagnostics(&payload, append(append([]string{}, snap.Notes...), snap.Hardware.Notes...)...)
	return payload
}

func buildSystemMeasurementMessage(fast FastSnapshot, osInfo OSInfo, disks []Disk, mode string, detailed bool) WSITTCPayload {
	identitySnap := Snapshot{Timestamp: fast.Timestamp, Hostname: fast.Hostname, OS: osInfo}
	payload := payloadBase(identitySnap, "system_measurement", mode, detailed)
	payload.Measurements = systemMeasurementsFromFast(fast, disks, detailed)
	if detailed {
		addJournalEvents(&payload, fast.JournalEvents)
		if fast.JournalError != "" {
			addDiagnostics(&payload, "Journal-Diagnose eingeschränkt: "+fast.JournalError)
		}
	}
	return payload
}

func buildDiskMeasurementMessage(snap Snapshot, mode string, detailed bool) WSITTCPayload {
	payload := payloadBase(snap, "disk_measurement", mode, detailed)
	payload.Measurements = diskMeasurementsFromDisks(snap.Disks, detailed)
	addDiagnostics(&payload, snap.Notes...)
	return payload
}

func printIdentitySummary(payload WSITTCPayload) {
	fmt.Printf("WS.ITTC Schema: %s\n", payload.SchemaVersion)
	fmt.Printf("Gerät: %s | Quelle %s | Host %s\n", payload.Device.ID, payload.Device.IDSource, payload.Device.Hostname)
	fmt.Printf("Agent: %s | Version %s | Instanz %s\n", payload.Agent.Name, payload.Agent.Version, payload.Agent.InstanceID)
	if payload.Device.BootID != "" {
		fmt.Printf("Boot-ID: %s\n", payload.Device.BootID)
	}
	if payload.Inventory == nil {
		return
	}
	if len(payload.Inventory.Disks) > 0 {
		fmt.Println("Datenträger:")
		for _, d := range payload.Inventory.Disks {
			fmt.Printf("  %s | %s | %s | %s | Quelle %s\n", d.ID, d.Path, d.Model, d.Serial, d.IDSource)
		}
	}
	if len(payload.Inventory.NetworkInterfaces) > 0 {
		fmt.Println("Netzwerk:")
		for _, n := range payload.Inventory.NetworkInterfaces {
			fmt.Printf("  %s | %s | %s | Quelle %s\n", n.ID, n.Interface, n.MAC, n.IDSource)
		}
	}
	if payload.Measurements != nil && len(payload.Measurements.Filesystems) > 0 {
		fmt.Println("Dateisysteme:")
		for _, fs := range payload.Measurements.Filesystems {
			label := fs.UUID
			if label == "" {
				label = fs.Mountpoint
			}
			fmt.Printf("  %s | %s | %s | Quelle %s\n", fs.ID, fs.Device, label, fs.IDSource)
		}
	}
}

func defaultAgentConfig() AgentConfig {
	return AgentConfig{
		SystemInterval:             5 * time.Minute,
		DiskInterval:               120 * time.Minute,
		MaintenanceSystemInterval:  1 * time.Minute,
		MaintenanceDiskInterval:    10 * time.Minute,
		MaintenanceDefaultDuration: 2 * time.Hour,
		JournalLookback:            15 * time.Minute,
		JournalMaxEvents:           100,
		TransportEnabled:           false,
		TransportEndpoint:          "",
		TransportTokenFile:         "/etc/wsittc-agent/agent.token",
		TransportTimeout:           15 * time.Second,
		TransportBatchSize:         20,
	}
}

func defaultConfigPath() string {
	if os.Geteuid() == 0 {
		return "/etc/wsittc-agent/config.toml"
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "./config.toml"
	}
	return filepath.Join(dir, "wsittc-agent", "config.toml")
}

func defaultStateDir() string {
	if os.Geteuid() == 0 {
		return "/var/lib/wsittc-agent"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "./state"
	}
	return filepath.Join(home, ".local", "state", "wsittc-agent")
}

func loadAgentConfig(path string) (AgentConfig, error) {
	cfg := defaultAgentConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}

	section := ""
	scanner := bufio.NewScanner(bytes.NewReader(data))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(stripTOMLComment(scanner.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return cfg, fmt.Errorf("%s:%d: ungültige Zeile", path, lineNo)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		value = strings.Trim(value, `"'`)
		fullKey := section + "." + key
		switch fullKey {
		case "intervals.system", "intervals.disk", "maintenance.system", "maintenance.disk", "maintenance.default_duration", "diagnostics.journal_lookback", "transport.timeout":
			d, err := time.ParseDuration(value)
			if err != nil {
				return cfg, fmt.Errorf("%s:%d: %s=%q ist kein gültiges Zeitintervall: %w", path, lineNo, key, value, err)
			}
			switch fullKey {
			case "intervals.system":
				cfg.SystemInterval = d
			case "intervals.disk":
				cfg.DiskInterval = d
			case "maintenance.system":
				cfg.MaintenanceSystemInterval = d
			case "maintenance.disk":
				cfg.MaintenanceDiskInterval = d
			case "maintenance.default_duration":
				cfg.MaintenanceDefaultDuration = d
			case "diagnostics.journal_lookback":
				cfg.JournalLookback = d
			case "transport.timeout":
				cfg.TransportTimeout = d
			}
		case "diagnostics.journal_max_events", "transport.batch_size":
			n, err := strconv.Atoi(value)
			if err != nil {
				return cfg, fmt.Errorf("%s:%d: %s=%q ist keine gültige Ganzzahl", path, lineNo, key, value)
			}
			if fullKey == "diagnostics.journal_max_events" {
				cfg.JournalMaxEvents = n
			} else {
				cfg.TransportBatchSize = n
			}
		case "transport.enabled":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return cfg, fmt.Errorf("%s:%d: %s=%q ist kein gültiger Boolean", path, lineNo, key, value)
			}
			cfg.TransportEnabled = b
		case "transport.endpoint":
			cfg.TransportEndpoint = strings.TrimSpace(value)
		case "transport.token_file":
			cfg.TransportTokenFile = strings.TrimSpace(value)
		default:
			return cfg, fmt.Errorf("%s:%d: unbekannte Konfigurationsoption %q", path, lineNo, fullKey)
		}
	}
	if err := scanner.Err(); err != nil {
		return cfg, err
	}
	if err := validateAgentConfig(cfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func stripTOMLComment(line string) string {
	var quote rune
	for i, r := range line {
		switch r {
		case '\'', '"':
			if quote == 0 {
				quote = r
			} else if quote == r {
				quote = 0
			}
		case '#':
			if quote == 0 {
				return line[:i]
			}
		}
	}
	return line
}

func validateAgentConfig(cfg AgentConfig) error {
	if cfg.SystemInterval < time.Minute {
		return fmt.Errorf("Systemintervall muss mindestens 1m betragen")
	}
	if cfg.DiskInterval < 5*time.Minute {
		return fmt.Errorf("Datenträgerintervall muss mindestens 5m betragen")
	}
	if cfg.MaintenanceSystemInterval < time.Minute {
		return fmt.Errorf("Systemintervall im Wartungsmodus muss mindestens 1m betragen")
	}
	if cfg.MaintenanceDiskInterval < 5*time.Minute {
		return fmt.Errorf("Datenträgerintervall im Wartungsmodus muss mindestens 5m betragen")
	}
	if cfg.MaintenanceDefaultDuration < time.Minute {
		return fmt.Errorf("Standarddauer des Wartungsmodus muss mindestens 1m betragen")
	}
	if cfg.JournalLookback < time.Minute || cfg.JournalLookback > 24*time.Hour {
		return fmt.Errorf("Journal-Zeitraum muss zwischen 1m und 24h liegen")
	}
	if cfg.JournalMaxEvents < 1 || cfg.JournalMaxEvents > 1000 {
		return fmt.Errorf("journal_max_events muss zwischen 1 und 1000 liegen")
	}
	if cfg.TransportTimeout < time.Second || cfg.TransportTimeout > 2*time.Minute {
		return fmt.Errorf("transport.timeout muss zwischen 1s und 2m liegen")
	}
	if cfg.TransportBatchSize < 1 || cfg.TransportBatchSize > 500 {
		return fmt.Errorf("transport.batch_size muss zwischen 1 und 500 liegen")
	}
	if cfg.TransportEnabled {
		if strings.TrimSpace(cfg.TransportEndpoint) == "" {
			return fmt.Errorf("transport.endpoint muss gesetzt sein, wenn transport.enabled=true")
		}
		u, err := url.Parse(cfg.TransportEndpoint)
		if err != nil || u.Host == "" {
			return fmt.Errorf("transport.endpoint ist keine gültige URL")
		}
		localHTTP := u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
		if u.Scheme != "https" && !localHTTP {
			return fmt.Errorf("transport.endpoint muss HTTPS verwenden; HTTP ist nur für localhost erlaubt")
		}
		if strings.TrimSpace(cfg.TransportTokenFile) == "" {
			return fmt.Errorf("transport.token_file muss gesetzt sein, wenn transport.enabled=true")
		}
	}
	return nil
}

func maintenanceDuration(value string, cfg AgentConfig) (time.Duration, error) {
	if strings.EqualFold(strings.TrimSpace(value), "default") {
		return cfg.MaintenanceDefaultDuration, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("%q ist keine gültige Dauer (Beispiel: 2h)", value)
	}
	if d < time.Minute {
		return 0, errors.New("Wartungsmodus muss mindestens 1m dauern")
	}
	return d, nil
}

func maintenanceStatePath(stateDir string) string {
	return filepath.Join(stateDir, "maintenance.json")
}

func saveMaintenanceState(stateDir string, state MaintenanceState) error {
	if err := os.MkdirAll(stateDir, 0750); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := maintenanceStatePath(stateDir) + ".tmp"
	if err := os.WriteFile(tmp, data, 0640); err != nil {
		return err
	}
	return os.Rename(tmp, maintenanceStatePath(stateDir))
}

func loadMaintenanceState(stateDir string) (MaintenanceState, error) {
	var state MaintenanceState
	data, err := os.ReadFile(maintenanceStatePath(stateDir))
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, err
	}
	return state, nil
}

func clearMaintenanceState(stateDir string) error {
	err := os.Remove(maintenanceStatePath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func inspectMaintenanceState(stateDir string, now time.Time) (MaintenanceState, bool, bool) {
	state, err := loadMaintenanceState(stateDir)
	if err != nil || state.Until.IsZero() {
		return MaintenanceState{}, false, false
	}
	if !now.Before(state.Until) {
		return state, false, true
	}
	return state, true, false
}

func activeMaintenanceState(stateDir string, now time.Time) (MaintenanceState, bool) {
	state, active, expired := inspectMaintenanceState(stateDir, now)
	if expired {
		_ = clearMaintenanceState(stateDir)
		return MaintenanceState{}, false
	}
	return state, active
}

func printMaintenanceExpired(cfg AgentConfig) {
	fmt.Printf("Wartungsmodus automatisch beendet; Normalbetrieb wieder aktiv | System %s | Datenträger %s\n", cfg.SystemInterval, cfg.DiskInterval)
}

func printScheduleStatus(cfg AgentConfig, stateDir, source string) {
	now := time.Now()
	fmt.Printf("Konfigurationsquelle: %s\n", source)
	state, active, expired := inspectMaintenanceState(stateDir, now)
	if active {
		fmt.Println("Messmodus: Wartung")
		fmt.Printf("Systemintervall: %s\n", cfg.MaintenanceSystemInterval)
		fmt.Printf("Datenträgerintervall: %s\n", cfg.MaintenanceDiskInterval)
		fmt.Printf("Journal-Diagnose: Rückblick %s | max. %d Ereignisse\n", cfg.JournalLookback, cfg.JournalMaxEvents)
		fmt.Printf("Wartungsmodus bis: %s\n", state.Until.Format("02.01.2006 15:04:05"))
		return
	}
	if expired {
		_ = clearMaintenanceState(stateDir)
		printMaintenanceExpired(cfg)
	}
	fmt.Println("Messmodus: Normalbetrieb")
	fmt.Printf("Systemintervall: %s\n", cfg.SystemInterval)
	fmt.Printf("Datenträgerintervall: %s\n", cfg.DiskInterval)
	fmt.Printf("Wartungsstandard: System %s | Datenträger %s | Dauer %s\n", cfg.MaintenanceSystemInterval, cfg.MaintenanceDiskInterval, cfg.MaintenanceDefaultDuration)
}

func activeMeasurementMode(stateDir string, now time.Time) (string, bool) {
	_, active, _ := inspectMaintenanceState(stateDir, now)
	if active {
		return "maintenance", true
	}
	return "normal", false
}

func prepareFastForMode(fast FastSnapshot, mode string, detailed bool) FastSnapshot {
	fast.Mode = mode
	fast.DetailLevel = "compact"
	if detailed {
		fast.DetailLevel = "detailed"
		return fast
	}
	fast.JournalEvents = nil
	fast.JournalError = ""
	fast.CPU = compactCPUInfo(fast.CPU)
	fast.Memory = compactMemoryInfo(fast.Memory)
	for i := range fast.Filesystems {
		fast.Filesystems[i].FreeBytes = 0
	}
	for i := range fast.DiskIO {
		fast.DiskIO[i].Reads = 0
		fast.DiskIO[i].Writes = 0
		fast.DiskIO[i].ReadTimeMS = 0
		fast.DiskIO[i].WriteTimeMS = 0
		fast.DiskIO[i].IOInProgress = 0
		fast.DiskIO[i].WeightedIOTimeMS = 0
	}
	for i := range fast.Network {
		fast.Network[i].Carrier = nil
		fast.Network[i].SpeedMbps = nil
		fast.Network[i].MTU = nil
		fast.Network[i].RXPackets = 0
		fast.Network[i].TXPackets = 0
	}
	return fast
}

func prepareHealthForMode(snap Snapshot, mode string, detailed bool) Snapshot {
	snap.Mode = mode
	snap.DetailLevel = "compact"
	if detailed {
		snap.DetailLevel = "detailed"
		return snap
	}
	for i := range snap.Disks {
		snap.Disks[i].WarningTempTimeMin = nil
		snap.Disks[i].CriticalTempTimeMin = nil
		snap.Disks[i].NVMeTemperatureSensors = nil
		snap.Disks[i].DataUnitsRead = nil
		snap.Disks[i].DataUnitsWritten = nil
		snap.Disks[i].HostReadCommands = nil
		snap.Disks[i].HostWriteCommands = nil
		snap.Disks[i].ControllerBusyTimeMin = nil
		snap.Disks[i].SMARTAttributes = nil
		snap.Disks[i].SMARTExitStatus = nil
		snap.Disks[i].SMARTTechnicalNotes = nil
	}
	return snap
}

func attachJournalDiagnostics(fast *FastSnapshot, since time.Time, maxEvents int) {
	events, err := readJournalEvents(since, maxEvents)
	fast.JournalEvents = events
	if err != nil {
		fast.JournalError = err.Error()
	}
}

func readJournalEvents(since time.Time, maxEvents int) ([]JournalEvent, error) {
	if maxEvents <= 0 {
		return nil, nil
	}
	if _, err := exec.LookPath("journalctl"); err != nil {
		return nil, errors.New("journalctl nicht verfügbar")
	}

	queries := [][]string{
		// Eigene Agent-Meldungen unabhängig davon, ob sie direkt per CLI oder über den systemd-Scheduler entstanden sind.
		{"--no-pager", "--quiet", "--output=json", "--since", "@" + strconv.FormatInt(since.Unix(), 10), "SYSLOG_IDENTIFIER=wsittc-agent"},
		// Kernel-Warnungen und schwerere Ereignisse (Hardware, Treiber, I/O, Netzwerk).
		{"--no-pager", "--quiet", "--output=json", "--since", "@" + strconv.FormatInt(since.Unix(), 10), "-k", "-p", "warning"},
		// Warnungen/Fehler des systemd-Managers selbst, z. B. fehlgeschlagene Units.
		{"--no-pager", "--quiet", "--output=json", "--since", "@" + strconv.FormatInt(since.Unix(), 10), "-p", "warning", "_PID=1"},
	}
	byID := map[string]JournalEvent{}
	var errs []string
	for qi, args := range queries {
		out, err := commandOutput(5*time.Second, "journalctl", args...)
		if err != nil {
			errs = append(errs, simplifyCmdErr(err))
			continue
		}
		scanner := bufio.NewScanner(bytes.NewReader(out))
		scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
		for scanner.Scan() {
			event, meta, ok := parseJournalJSONLine(scanner.Bytes())
			if !ok {
				continue
			}
			// Beim Agent-Service nur echte Ausgaben des Agent-Prozesses übernehmen.
			// Die minütlichen systemd-Start/Stop-Meldungen bleiben bewusst draußen.
			if qi == 0 && meta.Identifier != "wsittc-agent" && meta.Comm != "wsittc-agent" {
				continue
			}
			byID[event.ID] = event
		}
		if err := scanner.Err(); err != nil {
			errs = append(errs, err.Error())
		}
	}

	events := make([]JournalEvent, 0, len(byID))
	for _, event := range byID {
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].Timestamp.Equal(events[j].Timestamp) {
			return events[i].ID < events[j].ID
		}
		return events[i].Timestamp.Before(events[j].Timestamp)
	})
	if len(events) > maxEvents {
		events = events[len(events)-maxEvents:]
	}
	if len(errs) > 0 {
		return events, errors.New(strings.Join(errs, "; "))
	}
	return events, nil
}

type journalParseMeta struct {
	Identifier string
	Comm       string
}

func parseJournalJSONLine(line []byte) (JournalEvent, journalParseMeta, bool) {
	var raw map[string]any
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return JournalEvent{}, journalParseMeta{}, false
	}
	message := journalFieldString(raw, "MESSAGE")
	if message == "" {
		return JournalEvent{}, journalParseMeta{}, false
	}
	tsRaw := journalFieldString(raw, "__REALTIME_TIMESTAMP")
	micros, err := strconv.ParseInt(tsRaw, 10, 64)
	if err != nil || micros <= 0 {
		return JournalEvent{}, journalParseMeta{}, false
	}
	timestamp := time.Unix(0, micros*1000)
	priority := 6
	if p, err := strconv.Atoi(journalFieldString(raw, "PRIORITY")); err == nil && p >= 0 && p <= 7 {
		priority = p
	}
	unit := journalFieldString(raw, "_SYSTEMD_UNIT")
	identifier := journalFieldString(raw, "SYSLOG_IDENTIFIER")
	comm := journalFieldString(raw, "_COMM")
	transport := journalFieldString(raw, "_TRANSPORT")
	bootID := journalFieldString(raw, "_BOOT_ID")
	source := "systemd"
	if transport == "kernel" {
		source = "kernel"
	} else if identifier == "wsittc-agent" || comm == "wsittc-agent" {
		source = "wsittc_agent"
	}
	originalMessage := message
	truncated := false
	const maxMessageRunes = 2048
	runes := []rune(message)
	if len(runes) > maxMessageRunes {
		message = string(runes[:maxMessageRunes])
		truncated = true
	}
	event := JournalEvent{
		ID:           stableID("event", bootID, tsRaw, unit, identifier, originalMessage),
		Timestamp:    timestamp,
		Source:       source,
		EventType:    journalEventType(source, originalMessage),
		Unit:         unit,
		Priority:     priority,
		PriorityName: journalPriorityName(priority),
		Identifier:   identifier,
		Transport:    transport,
		Message:      message,
		Truncated:    truncated,
	}
	return event, journalParseMeta{Identifier: identifier, Comm: comm}, true
}

func writeAgentJournalEvent(message string) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return nil
	}
	if _, err := exec.LookPath("logger"); err != nil {
		return errors.New("logger nicht verfügbar")
	}
	_, err := commandOutput(3*time.Second, "logger", "-t", "wsittc-agent", "--", message)
	return err
}

func journalEventType(source, message string) string {
	if source != "wsittc_agent" {
		return ""
	}
	message = strings.TrimSpace(message)
	switch {
	case strings.HasPrefix(message, "Wartungsmodus aktiviert"):
		return "maintenance_started"
	case strings.HasPrefix(message, "Wartungsmodus automatisch beendet"):
		return "maintenance_ended"
	case strings.HasPrefix(message, "Wartungsmodus manuell beendet"):
		return "maintenance_ended_manual"
	default:
		return "agent_event"
	}
}

func journalFieldString(raw map[string]any, key string) string {
	v, ok := raw[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case []any:
		if len(x) > 0 {
			return strings.TrimSpace(fmt.Sprint(x[0]))
		}
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func journalPriorityName(priority int) string {
	names := []string{"emerg", "alert", "crit", "err", "warning", "notice", "info", "debug"}
	if priority < 0 || priority >= len(names) {
		return "unknown"
	}
	return names[priority]
}

func runScheduled(configPath, historyDir, outboxDir, stateDir string, now time.Time) error {
	cfg, err := loadAgentConfig(configPath)
	if err != nil {
		return err
	}
	if effective, _, policyErr := effectiveAgentConfig(cfg, stateDir); policyErr == nil {
		cfg = effective
	} else {
		fmt.Fprintln(os.Stderr, "Managed Policy ungültig; lokale Konfiguration aktiv:", policyErr)
	}
	_, active, expired := inspectMaintenanceState(stateDir, now)
	if expired {
		if err := clearMaintenanceState(stateDir); err != nil {
			return fmt.Errorf("abgelaufenen Wartungsmodus beenden: %w", err)
		}
		printMaintenanceExpired(cfg)
	}
	mode := "normal"
	detailed := false
	if active {
		mode = "maintenance"
		detailed = true
	}
	systemInterval := cfg.SystemInterval
	diskInterval := cfg.DiskInterval
	if detailed {
		systemInterval = cfg.MaintenanceSystemInterval
		diskInterval = cfg.MaintenanceDiskInterval
	}

	fastDue, err := historyMeasurementDue(historyDir, "fast", systemInterval, now)
	if err != nil {
		return err
	}
	healthDue, err := historyMeasurementDue(historyDir, "health", diskInterval, now)
	if err != nil {
		return err
	}
	queued := false

	if fastDue {
		fast := collectFastSnapshot()
		if detailed {
			since := now.Add(-cfg.JournalLookback)
			if last, err := latestHistoryTimestamp(historyDir, "fast"); err == nil && !last.IsZero() && last.After(since) && last.Before(now) {
				since = last
			}
			attachJournalDiagnostics(&fast, since, cfg.JournalMaxEvents)
		}
		fast = prepareFastForMode(fast, mode, detailed)
		if err := appendFastHistory(historyDir, fast); err != nil {
			return fmt.Errorf("Systemmessung: %w", err)
		}
		payload := buildSystemMeasurementMessage(fast, readOSInfo(), readDiskInventory(), mode, detailed)
		if _, err := enqueuePayload(outboxDir, payload); err != nil {
			return fmt.Errorf("Systemmessung puffern: %w", err)
		}
		queued = true
	}
	if healthDue {
		snap := prepareHealthForMode(collectDiskSnapshot(), mode, detailed)
		if err := appendHealthHistory(historyDir, snap); err != nil {
			return fmt.Errorf("Datenträgermessung: %w", err)
		}
		payload := buildDiskMeasurementMessage(snap, mode, detailed)
		if _, err := enqueuePayload(outboxDir, payload); err != nil {
			return fmt.Errorf("Datenträgermessung puffern: %w", err)
		}
		queued = true
	}
	if queued && cfg.TransportEnabled {
		if _, err := syncOutboxWithPolicy(cfg, outboxDir, stateDir); err != nil {
			fmt.Fprintln(os.Stderr, "WS.ITTC-Übertragung vorübergehend nicht möglich; Daten bleiben gepuffert:", err)
		}
	}
	return nil
}

func historyMeasurementDue(dir, prefix string, interval time.Duration, now time.Time) (bool, error) {
	last, err := latestHistoryTimestamp(dir, prefix)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		return false, err
	}
	if last.IsZero() {
		return true, nil
	}
	if now.Before(last) {
		return true, nil
	}
	return now.Sub(last) >= interval, nil
}

func latestHistoryTimestamp(dir, prefix string) (time.Time, error) {
	paths, err := historyFiles(dir, prefix)
	if err != nil {
		return time.Time{}, err
	}
	if len(paths) == 0 {
		return time.Time{}, os.ErrNotExist
	}
	var latest time.Time
	for _, path := range paths {
		t, err := lastHistoryTimestamp(path)
		if err != nil {
			continue
		}
		if t.After(latest) {
			latest = t
		}
	}
	return latest, nil
}

func lastHistoryTimestamp(path string) (time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, err
	}
	defer f.Close()
	var last time.Time
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for s.Scan() {
		var head struct {
			Timestamp time.Time `json:"timestamp"`
		}
		if json.Unmarshal(s.Bytes(), &head) == nil && !head.Timestamp.IsZero() {
			last = head.Timestamp
		}
	}
	if err := s.Err(); err != nil {
		return time.Time{}, err
	}
	return last, nil
}

func defaultHistoryDir() string {
	if os.Geteuid() == 0 {
		return "/var/lib/wsittc-agent/history"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "./history"
	}
	return filepath.Join(home, ".local", "share", "wsittc-agent", "history")
}

func defaultOutboxDir() string {
	if os.Geteuid() == 0 {
		return "/var/lib/wsittc-agent/outbox"
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "./outbox"
	}
	return filepath.Join(home, ".local", "state", "wsittc-agent", "outbox")
}

type SyncResult struct {
	Sent        int
	Quarantined int
	Remaining   int
	PolicyHint  *PolicyHint
}

func enqueuePayload(dir string, payload WSITTCPayload) (string, error) {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s_%s.json", payload.CollectedAt.UTC().Format("20060102T150405.000000000Z"), payload.MessageID)
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0640); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return path, nil
}

func outboxFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") || strings.HasSuffix(entry.Name(), ".tmp.json") {
			continue
		}
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}
	sort.Strings(paths)
	return paths, nil
}

func printOutboxStatus(dir string) error {
	paths, err := outboxFiles(dir)
	if err != nil {
		return err
	}
	var total int64
	for _, path := range paths {
		if st, err := os.Stat(path); err == nil {
			total += st.Size()
		}
	}
	failedPaths, err := outboxFiles(filepath.Join(dir, "failed"))
	if err != nil {
		return err
	}
	var failedTotal int64
	for _, path := range failedPaths {
		if st, err := os.Stat(path); err == nil {
			failedTotal += st.Size()
		}
	}
	fmt.Printf("WS.ITTC Outbox: %d Nachricht(en) | %s\n", len(paths), humanBytes(uint64(total)))
	if len(paths) > 0 {
		fmt.Printf("Älteste: %s\n", filepath.Base(paths[0]))
		fmt.Printf("Neueste: %s\n", filepath.Base(paths[len(paths)-1]))
	}
	if len(failedPaths) > 0 {
		fmt.Printf("Quarantäne: %d Nachricht(en) | %s | %s\n", len(failedPaths), humanBytes(uint64(failedTotal)), filepath.Join(dir, "failed"))
	}
	return nil
}

func readTransportToken(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return "", errors.New("Token-Datei ist leer")
	}
	return token, nil
}

func quarantineOutboxFile(path string) (string, error) {
	dir := filepath.Join(filepath.Dir(path), "failed")
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", err
	}
	target := filepath.Join(dir, filepath.Base(path))
	if _, err := os.Stat(target); err == nil {
		target = filepath.Join(dir, time.Now().UTC().Format("20060102T150405.000000000Z")+"_"+filepath.Base(path))
	}
	if err := os.Rename(path, target); err != nil {
		return "", err
	}
	return target, nil
}

func verifyOutbox(dir string) (valid, invalid int, err error) {
	paths, err := outboxFiles(dir)
	if err != nil {
		return 0, 0, err
	}
	for _, path := range paths {
		b, readErr := os.ReadFile(path)
		if readErr != nil {
			return valid, invalid, readErr
		}
		var payload WSITTCPayload
		if json.Unmarshal(b, &payload) != nil || payload.SchemaVersion == "" || payload.MessageID == "" || payload.MessageType == "" {
			invalid++
		} else {
			valid++
		}
	}
	return valid, invalid, nil
}

func syncOutbox(cfg AgentConfig, dir string) (SyncResult, error) {
	return syncOutboxInternal(cfg, dir, "", false)
}

func syncOutboxWithPolicy(cfg AgentConfig, dir, stateDir string) (SyncResult, error) {
	return syncOutboxInternal(cfg, dir, stateDir, true)
}

func syncOutboxInternal(cfg AgentConfig, dir, stateDir string, policyControl bool) (SyncResult, error) {
	paths, err := outboxFiles(dir)
	if err != nil {
		return SyncResult{}, err
	}
	if !cfg.TransportEnabled {
		return SyncResult{Remaining: len(paths)}, nil
	}
	token, err := readTransportToken(cfg.TransportTokenFile)
	if err != nil {
		return SyncResult{Remaining: len(paths)}, fmt.Errorf("Agent-Token lesen: %w", err)
	}
	client := &http.Client{Timeout: cfg.TransportTimeout}
	limit := cfg.TransportBatchSize
	if limit > len(paths) {
		limit = len(paths)
	}
	result := SyncResult{Remaining: len(paths)}
	for _, path := range paths[:limit] {
		data, err := os.ReadFile(path)
		if err != nil {
			return result, err
		}
		var head WSITTCPayload
		if err := json.Unmarshal(data, &head); err != nil || head.SchemaVersion == "" || head.MessageID == "" || head.MessageType == "" {
			if _, qerr := quarantineOutboxFile(path); qerr != nil {
				return result, fmt.Errorf("ungültige Outbox-Nachricht %s konnte nicht quarantänisiert werden: %w", filepath.Base(path), qerr)
			}
			result.Quarantined++
			result.Remaining--
			continue
		}
		req, err := http.NewRequest(http.MethodPost, cfg.TransportEndpoint, bytes.NewReader(data))
		if err != nil {
			return result, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("User-Agent", "wsittc-linux-agent/"+version)
		req.Header.Set("X-WSITTC-Schema-Version", head.SchemaVersion)
		req.Header.Set("X-WSITTC-Message-ID", head.MessageID)
		resp, err := client.Do(req)
		if err != nil {
			return result, err
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return result, fmt.Errorf("WS.ITTC antwortet mit HTTP %d", resp.StatusCode)
		}
		if hint, hintErr := policyHintFromHeader(resp.Header); hintErr == nil {
			result.PolicyHint = mergePolicyHint(result.PolicyHint, hint)
		}
		if err := os.Remove(path); err != nil {
			return result, fmt.Errorf("bestätigte Outbox-Nachricht löschen: %w", err)
		}
		result.Sent++
		result.Remaining--
	}
	if policyControl && result.PolicyHint != nil {
		if err := reconcilePolicy(cfg, stateDir, token, client, result.PolicyHint); err != nil {
			fmt.Fprintln(os.Stderr, "Policy-Abgleich vorübergehend nicht möglich; letzte gültige Konfiguration bleibt aktiv:", err)
		}
	}
	return result, nil
}

func collectSnapshot() Snapshot {
	hostname, _ := os.Hostname()
	memory := readMemory()
	snap := Snapshot{
		Version:   version,
		Timestamp: time.Now(),
		Hostname:  hostname,
		OS:        readOSInfo(),
		Uptime:    readUptime(),
		CPU:       readCPU(),
		Memory:    memory,
		Hardware:  readHardwareInfo(memory.TotalBytes),
	}
	snap.Filesystems = readFilesystems()
	snap.DiskIO = readDiskIOCounters()
	snap.Network = readNetworkCounters()
	snap.Disks = readDisks()
	attachDiskStorage(snap.Disks, snap.Filesystems)
	if _, err := exec.LookPath("smartctl"); err != nil {
		snap.Notes = append(snap.Notes, "SMART-Analyse eingeschränkt: smartctl fehlt. Debian: sudo apt update && sudo apt install smartmontools")
	}
	return snap
}

func collectDiskSnapshot() Snapshot {
	hostname, _ := os.Hostname()
	snap := Snapshot{
		Version:   version,
		Timestamp: time.Now(),
		Hostname:  hostname,
		OS:        readOSInfo(),
	}
	snap.Filesystems = readFilesystems()
	snap.Disks = readDisks()
	attachDiskStorage(snap.Disks, snap.Filesystems)
	if _, err := exec.LookPath("smartctl"); err != nil {
		snap.Notes = append(snap.Notes, "SMART-Analyse eingeschränkt: smartctl fehlt. Debian: sudo apt update && sudo apt install smartmontools")
	}
	return snap
}

func collectFastSnapshot() FastSnapshot {
	hostname, _ := os.Hostname()
	fast := FastSnapshot{
		Version:     version,
		Timestamp:   time.Now(),
		Hostname:    hostname,
		Uptime:      readUptime(),
		CPU:         readCPU(),
		Memory:      readMemory(),
		Filesystems: readFilesystems(),
		DiskIO:      readDiskIOCounters(),
		Network:     readNetworkCounters(),
	}
	return fast
}

func readDiskIOCounters() []DiskIOCounter {
	b, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return nil
	}
	out := []DiskIOCounter{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 14 {
			continue
		}
		name := f[2]
		if shouldSkipBlockDevice(name) {
			continue
		}
		if _, err := os.Stat(filepath.Join("/sys/block", name)); err != nil {
			continue
		}
		reads, e1 := strconv.ParseUint(f[3], 10, 64)
		sectorsRead, e2 := strconv.ParseUint(f[5], 10, 64)
		readMS, e3 := strconv.ParseUint(f[6], 10, 64)
		writes, e4 := strconv.ParseUint(f[7], 10, 64)
		sectorsWritten, e5 := strconv.ParseUint(f[9], 10, 64)
		writeMS, e6 := strconv.ParseUint(f[10], 10, 64)
		inProgress, e7 := strconv.ParseUint(f[11], 10, 64)
		ioMS, e8 := strconv.ParseUint(f[12], 10, 64)
		weightedMS, e9 := strconv.ParseUint(f[13], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil || e6 != nil || e7 != nil || e8 != nil || e9 != nil {
			continue
		}
		out = append(out, DiskIOCounter{
			Name: name, ReadBytes: sectorsRead * 512, WriteBytes: sectorsWritten * 512, Reads: reads, Writes: writes,
			ReadTimeMS: readMS, WriteTimeMS: writeMS, IOInProgress: inProgress, IOTimeMS: ioMS, WeightedIOTimeMS: weightedMS,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func shouldSkipBlockDevice(name string) bool {
	for _, prefix := range []string{"loop", "ram", "zram", "fd"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func readNetworkCounters() []NetworkCounter {
	b, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		return nil
	}
	out := []NetworkCounter{}
	for _, line := range strings.Split(string(b), "\n") {
		if !strings.Contains(line, ":") {
			continue
		}
		left, right, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		iface := strings.TrimSpace(left)
		if iface == "" || iface == "lo" {
			continue
		}
		f := strings.Fields(right)
		if len(f) < 16 {
			continue
		}
		vals := make([]uint64, 16)
		valid := true
		for i := 0; i < 16; i++ {
			v, err := strconv.ParseUint(f[i], 10, 64)
			if err != nil {
				valid = false
				break
			}
			vals[i] = v
		}
		if !valid {
			continue
		}
		n := NetworkCounter{
			Interface: iface, RXBytes: vals[0], RXPackets: vals[1], RXErrors: vals[2], RXDropped: vals[3],
			TXBytes: vals[8], TXPackets: vals[9], TXErrors: vals[10], TXDropped: vals[11],
		}
		enrichNetworkMetadata(&n)
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Interface < out[j].Interface })
	return out
}

func enrichNetworkMetadata(n *NetworkCounter) {
	if n == nil || n.Interface == "" {
		return
	}
	base := filepath.Join("/sys/class/net", n.Interface)
	if raw, err := os.ReadFile(filepath.Join(base, "address")); err == nil {
		n.MAC = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile(filepath.Join(base, "operstate")); err == nil {
		n.State = strings.TrimSpace(string(raw))
	}
	if raw, err := os.ReadFile(filepath.Join(base, "carrier")); err == nil {
		if v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil {
			x := v == 1
			n.Carrier = &x
		}
	}
	if raw, err := os.ReadFile(filepath.Join(base, "speed")); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64); err == nil && v > 0 {
			x := uint64(v)
			n.SpeedMbps = &x
		}
	}
	if raw, err := os.ReadFile(filepath.Join(base, "mtu")); err == nil {
		if v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil && v > 0 {
			n.MTU = &v
		}
	}
}

func readOSInfo() OSInfo {
	info := OSInfo{Arch: runtime.GOARCH}
	b, _ := os.ReadFile("/etc/os-release")
	vals := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			vals[k] = strings.Trim(v, "\"")
		}
	}
	info.Name = vals["NAME"]
	info.Version = vals["VERSION_ID"]
	info.PrettyName = vals["PRETTY_NAME"]
	out, _ := commandOutput(3*time.Second, "uname", "-r")
	info.Kernel = strings.TrimSpace(string(out))
	return info
}

func readHardwareInfo(totalMemory uint64) HardwareInfo {
	hw := HardwareInfo{
		System: readSystemHardware(),
		CPU:    readCPUHardware(),
		Memory: MemoryHardware{TotalBytes: totalMemory},
		GPUs:   readGPUHardware(),
	}
	if modules, ok := readMemoryModules(); ok {
		hw.Memory.Modules = modules
	} else {
		hw.Notes = append(hw.Notes, "RAM-Moduldetails nicht verfügbar; für DIMM-Informationen dmidecode installieren und Agent mit sudo ausführen")
	}
	if _, err := exec.LookPath("lspci"); err != nil {
		hw.Notes = append(hw.Notes, "GPU-Hardwaredetails eingeschränkt: lspci fehlt (Debian-Paket pciutils)")
	}
	return hw
}

func readSystemHardware() SystemHardware {
	return SystemHardware{
		Vendor:      readTrimmedFile("/sys/class/dmi/id/sys_vendor"),
		Product:     readTrimmedFile("/sys/class/dmi/id/product_name"),
		Version:     readTrimmedFile("/sys/class/dmi/id/product_version"),
		BoardVendor: readTrimmedFile("/sys/class/dmi/id/board_vendor"),
		BoardName:   readTrimmedFile("/sys/class/dmi/id/board_name"),
		BIOSVendor:  readTrimmedFile("/sys/class/dmi/id/bios_vendor"),
		BIOSVersion: readTrimmedFile("/sys/class/dmi/id/bios_version"),
		BIOSDate:    readTrimmedFile("/sys/class/dmi/id/bios_date"),
	}
}

func readTrimmedFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

type lscpuJSON struct {
	LSCPU []struct {
		Field string `json:"field"`
		Data  string `json:"data"`
	} `json:"lscpu"`
}

func readCPUHardware() CPUHardware {
	hw := CPUHardware{Architecture: runtime.GOARCH, LogicalCPUs: runtime.NumCPU()}
	cmd := exec.Command("lscpu", "-J")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	raw, err := cmd.Output()
	if err == nil {
		var data lscpuJSON
		if json.Unmarshal(raw, &data) == nil {
			vals := map[string]string{}
			for _, row := range data.LSCPU {
				vals[strings.TrimSuffix(strings.TrimSpace(row.Field), ":")] = strings.TrimSpace(row.Data)
			}
			hw.Architecture = firstNonEmpty(vals["Architecture"], hw.Architecture)
			hw.Model = vals["Model name"]
			hw.Vendor = vals["Vendor ID"]
			hw.Sockets = atoiDefault(vals["Socket(s)"], 0)
			hw.PhysicalCores = atoiDefault(vals["Core(s) per socket"], 0) * hw.Sockets
			hw.ThreadsPerCore = atoiDefault(vals["Thread(s) per core"], 0)
			hw.LogicalCPUs = atoiDefault(vals["CPU(s)"], hw.LogicalCPUs)
			hw.Virtualization = vals["Virtualization"]
			if mhz, err := strconv.ParseFloat(vals["CPU max MHz"], 64); err == nil {
				hw.MaxMHz = round1(mhz)
			}
		}
	}
	if hw.Model == "" || hw.Vendor == "" {
		b, _ := os.ReadFile("/proc/cpuinfo")
		for _, line := range strings.Split(string(b), "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if hw.Model == "" && k == "model name" {
				hw.Model = v
			}
			if hw.Vendor == "" && k == "vendor_id" {
				hw.Vendor = v
			}
			if hw.Model != "" && hw.Vendor != "" {
				break
			}
		}
	}
	return hw
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func atoiDefault(s string, def int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return def
	}
	return v
}

func readMemoryModules() ([]MemoryModule, bool) {
	path, err := exec.LookPath("dmidecode")
	if err != nil {
		return nil, false
	}
	cmd := exec.Command(path, "--type", "17")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	raw, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	modules := parseMemoryModules(string(raw))
	return modules, len(modules) > 0
}

func parseMemoryModules(raw string) []MemoryModule {
	var modules []MemoryModule
	var cur *MemoryModule
	flush := func() {
		if cur == nil {
			return
		}
		if cur.Size != "" && !strings.EqualFold(cur.Size, "No Module Installed") && cur.Size != "0 MB" {
			modules = append(modules, *cur)
		}
		cur = nil
	}
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "Memory Device" {
			flush()
			cur = &MemoryModule{}
			continue
		}
		if cur == nil {
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "Locator":
			cur.Locator = v
		case "Bank Locator":
			cur.BankLocator = v
		case "Size":
			cur.Size = v
		case "Type":
			cur.Type = v
		case "Speed":
			cur.Speed = v
		case "Configured Memory Speed", "Configured Clock Speed":
			cur.ConfiguredSpeed = v
		case "Manufacturer":
			cur.Manufacturer = cleanDMIValue(v)
		case "Part Number":
			cur.PartNumber = cleanDMIValue(v)
		}
	}
	flush()
	return modules
}

func cleanDMIValue(v string) string {
	v = strings.TrimSpace(v)
	for _, unknown := range []string{"Unknown", "Not Specified", "Not Provided", "None"} {
		if strings.EqualFold(v, unknown) {
			return ""
		}
	}
	return v
}

func readGPUHardware() []GPUHardware {
	path, err := exec.LookPath("lspci")
	if err != nil {
		return nil
	}
	cmd := exec.Command(path, "-D", "-nn")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	out := []GPUHardware{}
	for _, line := range strings.Split(string(raw), "\n") {
		if !(strings.Contains(line, " VGA compatible controller ") || strings.Contains(line, " 3D controller ") || strings.Contains(line, " Display controller ")) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		addr := fields[0]
		desc := strings.TrimSpace(strings.TrimPrefix(line, addr))
		driver := readPCIDriver(path, addr)
		out = append(out, GPUHardware{Address: addr, Description: desc, Driver: driver})
	}
	return out
}

func readPCIDriver(lspciPath, address string) string {
	cmd := exec.Command(lspciPath, "-D", "-s", address, "-k")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	raw, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Kernel driver in use:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Kernel driver in use:"))
		}
	}
	return ""
}

func readUptime() UptimeInfo {
	b, _ := os.ReadFile("/proc/uptime")
	f := strings.Fields(string(b))
	var sec uint64
	if len(f) > 0 {
		if x, err := strconv.ParseFloat(f[0], 64); err == nil {
			sec = uint64(x)
		}
	}
	return UptimeInfo{Seconds: sec, Human: formatDuration(sec)}
}

func readCPU() CPUInfo {
	a := readCPUTimes()
	time.Sleep(250 * time.Millisecond)
	b := readCPUTimes()
	usage := 0.0
	if b.total > a.total {
		total := b.total - a.total
		idle := b.idle - a.idle
		usage = (float64(total-idle) / float64(total)) * 100
	}
	load1, load5, load15 := 0.0, 0.0, 0.0
	if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
		f := strings.Fields(string(raw))
		if len(f) >= 3 {
			load1, _ = strconv.ParseFloat(f[0], 64)
			load5, _ = strconv.ParseFloat(f[1], 64)
			load15, _ = strconv.ParseFloat(f[2], 64)
		}
	}
	temp, source, label, sensors := readCPUTemperatures()
	freq := readCPUFrequencyMHz()
	return CPUInfo{
		UsagePercent: round1(usage), Load1: load1, Load5: load5, Load15: load15, Cores: runtime.NumCPU(), FrequencyMHz: freq,
		TemperatureC: temp, TemperatureSource: source, TemperatureLabel: label, TemperatureSensors: sensors,
	}
}

func readCPUFrequencyMHz() *float64 {
	paths, _ := filepath.Glob("/sys/devices/system/cpu/cpu[0-9]*/cpufreq/scaling_cur_freq")
	var sum float64
	var count int
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		khz, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil || khz <= 0 {
			continue
		}
		sum += khz / 1000.0
		count++
	}
	if count == 0 {
		return nil
	}
	v := round1(sum / float64(count))
	return &v
}

func readCPUTimes() cpuTimes {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuTimes{}
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	if !s.Scan() {
		return cpuTimes{}
	}
	fields := strings.Fields(s.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return cpuTimes{}
	}
	vals := make([]uint64, 0, len(fields)-1)
	for _, x := range fields[1:] {
		v, _ := strconv.ParseUint(x, 10, 64)
		vals = append(vals, v)
	}
	var total uint64
	for _, v := range vals {
		total += v
	}
	idle := vals[3]
	if len(vals) > 4 {
		idle += vals[4]
	}
	return cpuTimes{total: total, idle: idle}
}

func readMemory() MemoryInfo {
	m := map[string]uint64{}
	f, err := os.Open("/proc/meminfo")
	if err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			parts := strings.Fields(s.Text())
			if len(parts) >= 2 {
				k := strings.TrimSuffix(parts[0], ":")
				v, _ := strconv.ParseUint(parts[1], 10, 64)
				m[k] = v * 1024
			}
		}
	}
	total := m["MemTotal"]
	avail := m["MemAvailable"]
	used := uint64(0)
	if total >= avail {
		used = total - avail
	}
	usedPct := pct(used, total)
	swapTotal := m["SwapTotal"]
	swapFree := m["SwapFree"]
	swapUsed := uint64(0)
	if swapTotal >= swapFree {
		swapUsed = swapTotal - swapFree
	}
	return MemoryInfo{
		TotalBytes: total, AvailableBytes: avail, FreeBytes: m["MemFree"], UsedBytes: used, UsedPercent: round1(usedPct),
		CachedBytes: m["Cached"] + m["SReclaimable"], BuffersBytes: m["Buffers"],
		SwapTotalBytes: swapTotal, SwapFreeBytes: swapFree, SwapUsedBytes: swapUsed, SwapUsedPct: round1(pct(swapUsed, swapTotal)),
	}
}

func filesystemUsage(blocks, bfree, bavail, blockSize uint64) (total, used, free, available uint64, usedPct float64) {
	total = blocks * blockSize
	free = bfree * blockSize
	available = bavail * blockSize
	if total >= free {
		used = total - free
	}
	denom := used + available
	usedPct = round1(pct(used, denom))
	return
}

func readFilesystems() []Filesystem {
	var stat syscall.Statfs_t
	mounts := parseMounts()
	seen := map[string]bool{}
	out := []Filesystem{}
	for _, m := range mounts {
		if seen[m.mountpoint] || shouldSkipFS(m.fstype) {
			continue
		}
		seen[m.mountpoint] = true
		if err := syscall.Statfs(m.mountpoint, &stat); err != nil {
			continue
		}
		total, used, free, available, usedPct := filesystemUsage(stat.Blocks, stat.Bfree, stat.Bavail, uint64(stat.Bsize))
		if total == 0 {
			continue
		}
		out = append(out, Filesystem{
			Device: m.device, Mountpoint: m.mountpoint, FSType: m.fstype,
			TotalBytes: total, UsedBytes: used, FreeBytes: free, AvailableBytes: available, UsedPercent: usedPct,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Mountpoint < out[j].Mountpoint })
	return out
}

type mountInfo struct{ device, mountpoint, fstype string }

func parseMounts() []mountInfo {
	b, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		return nil
	}
	out := []mountInfo{}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		mp := strings.ReplaceAll(strings.ReplaceAll(f[1], "\\040", " "), "\\011", "\t")
		out = append(out, mountInfo{device: f[0], mountpoint: mp, fstype: f[2]})
	}
	return out
}

func shouldSkipFS(fs string) bool {
	skip := map[string]bool{"proc": true, "sysfs": true, "devtmpfs": true, "devpts": true, "tmpfs": true, "cgroup": true, "cgroup2": true, "pstore": true, "securityfs": true, "debugfs": true, "tracefs": true, "configfs": true, "fusectl": true, "mqueue": true, "hugetlbfs": true, "rpc_pipefs": true, "autofs": true, "binfmt_misc": true, "overlay": true, "squashfs": true, "virtiofs": true, "efivarfs": true, "ramfs": true, "nsfs": true}
	return skip[fs]
}

func readDiskInventory() []Disk {
	raw, err := commandOutput(5*time.Second, "lsblk", "-J", "-b", "-o", "NAME,PATH,TYPE,FSTYPE,SIZE,MOUNTPOINTS,MODEL,SERIAL,ROTA,TRAN,VENDOR,WWN")
	if err != nil {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var data lsblkOutput
	if err := dec.Decode(&data); err != nil {
		return nil
	}
	disks := []Disk{}
	for _, dev := range data.Blockdevices {
		if dev.Type != "disk" {
			continue
		}
		disks = append(disks, Disk{
			Name: dev.Name, Path: dev.Path, Model: ptrStr(dev.Model), Serial: ptrStr(dev.Serial), Vendor: ptrStr(dev.Vendor), Transport: ptrStr(dev.Tran), WWN: ptrStr(dev.WWN),
			CapacityBytes: numberUint64(dev.Size), Kind: diskKind(dev), Mountpoints: collectMountpoints(dev),
		})
	}
	return disks
}

func readDisks() []Disk {
	disks := readDiskInventory()
	for i := range disks {
		enrichSMART(&disks[i])
	}
	return disks
}

func diskKind(d lsblkDevice) string {
	name := strings.ToLower(d.Name)
	tran := strings.ToLower(ptrStr(d.Tran))
	if strings.HasPrefix(name, "nvme") || tran == "nvme" {
		return "nvme"
	}
	if strings.HasPrefix(name, "vd") || tran == "virtio" {
		return "virtual"
	}
	if d.Rota != nil && *d.Rota {
		return "hdd"
	}
	return "ssd"
}

func collectMountpoints(d lsblkDevice) []string {
	set := map[string]bool{}
	var walk func(lsblkDevice)
	walk = func(x lsblkDevice) {
		for _, p := range x.Mountpoints {
			if p != nil && *p != "" {
				set[*p] = true
			}
		}
		for _, c := range x.Children {
			walk(c)
		}
	}
	walk(d)
	out := make([]string, 0, len(set))
	for x := range set {
		out = append(out, x)
	}
	sort.Strings(out)
	return out
}

func enrichSMART(d *Disk) {
	smartctl, err := exec.LookPath("smartctl")
	if err != nil {
		d.SMARTError = "smartctl fehlt; vollständige SMART-/NVMe-Auswertung benötigt smartmontools"
		return
	}
	raw, cmdErr := commandCombinedOutput(20*time.Second, smartctl, "-a", "-j", d.Path)
	if len(raw) == 0 {
		d.SMARTError = simplifyCmdErr(cmdErr)
		return
	}
	var obj map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		d.SMARTError = "SMART-Ausgabe konnte nicht gelesen werden: " + err.Error()
		return
	}
	d.SMARTAvailable = true
	if v, ok := stringAt(obj, "firmware_version"); ok {
		d.Firmware = v
	}
	if d.WWN == "" {
		d.WWN = parseWWN(obj)
	}
	if v, ok := nestedBool(obj, "smart_support", "enabled"); ok {
		d.SMARTEnabled = &v
	}
	if v, ok := nestedBool(obj, "smart_status", "passed"); ok {
		d.SMARTPassed = &v
	}
	if v, ok := nestedFloat(obj, "temperature", "current"); ok {
		d.TemperatureC = &v
	}
	if v, ok := nestedUint(obj, "power_on_time", "hours"); ok {
		d.PowerOnHours = &v
	}
	if v, ok := numberAt(obj, "power_cycle_count"); ok {
		d.PowerCycles = &v
	}

	parseNVMeHealth(obj, d)

	parseATAAttrs(obj, d)

	// smartctl liefert einen Bitmasken-Exitstatus. Ein von 0 abweichender Status
	// bedeutet nicht automatisch, dass der Datenträger defekt ist. Besonders Bit 2
	// (Wert 4) kann eine nicht vollständig unterstützte SMART-Abfrage anzeigen,
	// obwohl die für WS.ITTC wichtigen Health-Daten verwertbar sind.
	exitStatus, ok := smartctlExitStatus(obj, cmdErr)
	if ok {
		d.SMARTExitStatus = &exitStatus
		classifySMARTExit(d, exitStatus)
	}
}

const (
	smartExitCommandError = 1 << 0
	smartExitDeviceError  = 1 << 1
	smartExitSMARTCommand = 1 << 2
	smartExitStatusFail   = 1 << 3
	smartExitPrefailAttr  = 1 << 4
	smartExitAgeAttr      = 1 << 5
	smartExitErrorLog     = 1 << 6
	smartExitSelfTestLog  = 1 << 7
)

func smartctlExitStatus(obj map[string]any, cmdErr error) (int, bool) {
	if sc, ok := obj["smartctl"].(map[string]any); ok {
		if v, ok := numberAt(sc, "exit_status"); ok {
			return int(v), true
		}
	}
	if cmdErr == nil {
		return 0, true
	}
	var exitErr *exec.ExitError
	if errors.As(cmdErr, &exitErr) {
		return exitErr.ExitCode(), true
	}
	return 0, false
}

func smartCoreDataPresent(d *Disk) bool {
	return d.SMARTPassed != nil || d.TemperatureC != nil || d.PowerOnHours != nil ||
		d.PowerCycles != nil || d.PercentageUsed != nil || d.AvailableSparePct != nil || d.AvailableSpareThreshold != nil ||
		d.MediaErrors != nil || d.CriticalWarning != nil || d.ErrorLogEntries != nil ||
		d.ReallocatedSectors != nil || d.PendingSectors != nil || d.OfflineUncorrectable != nil
}

func classifySMARTExit(d *Disk, status int) {
	if status == 0 {
		return
	}
	if status&smartExitCommandError != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "smartctl meldet einen Kommando- oder internen Fehler")
	}
	if status&smartExitDeviceError != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "Datenträger konnte von smartctl nicht vollständig geöffnet oder identifiziert werden")
	}
	if status&smartExitSMARTCommand != 0 {
		if smartCoreDataPresent(d) {
			d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "Einzelne SMART-Funktion nicht vollständig verfügbar; verwertbare Health-Kerndaten wurden gelesen")
		} else {
			d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "SMART-Kommandos konnten nicht vollständig ausgeführt werden")
		}
	}
	if status&smartExitStatusFail != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "SMART-Gesamtstatus meldet einen Fehler")
		failed := false
		d.SMARTPassed = &failed
	}
	if status&smartExitPrefailAttr != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "Mindestens ein Vorwarn-SMART-Attribut hat seinen Grenzwert erreicht")
	}
	if status&smartExitAgeAttr != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "SMART meldet einen Alterungs- oder historischen Attributfehler")
	}
	if status&smartExitErrorLog != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "SMART-Fehlerprotokoll enthält Einträge")
	}
	if status&smartExitSelfTestLog != 0 {
		d.SMARTTechnicalNotes = append(d.SMARTTechnicalNotes, "SMART-Selbsttestprotokoll enthält Fehler")
	}

	// Nur echte Zugriffs-/Kommando-Probleme ohne verwertbare Kerndaten machen die
	// SMART-Auswertung unbrauchbar. Ein Exitstatus 4 allein ist ausdrücklich kein
	// Health-Fehler.
	if !smartCoreDataPresent(d) && status&(smartExitCommandError|smartExitDeviceError|smartExitSMARTCommand) != 0 {
		d.SMARTAvailable = false
		d.SMARTError = "SMART-/Health-Kerndaten konnten nicht zuverlässig gelesen werden"
	}
}

func parseNVMeHealth(obj map[string]any, d *Disk) {
	nv, ok := obj["nvme_smart_health_information_log"].(map[string]any)
	if !ok {
		return
	}
	if v, ok := numberAt(nv, "temperature"); ok {
		x := float64(v)
		d.TemperatureC = &x
	}
	if v, ok := numberAt(nv, "power_on_hours"); ok {
		d.PowerOnHours = &v
	}
	if v, ok := numberAt(nv, "power_cycles"); ok {
		d.PowerCycles = &v
	}
	if v, ok := floatAt(nv, "percentage_used"); ok {
		d.PercentageUsed = &v
	}
	if v, ok := floatAt(nv, "available_spare"); ok {
		d.AvailableSparePct = &v
	}
	if v, ok := floatAt(nv, "available_spare_threshold"); ok {
		d.AvailableSpareThreshold = &v
	}
	if v, ok := numberAt(nv, "unsafe_shutdowns"); ok {
		d.UnsafeShutdowns = &v
	}
	if v, ok := numberAt(nv, "media_errors"); ok {
		d.MediaErrors = &v
	}
	if v, ok := numberAt(nv, "critical_warning"); ok {
		d.CriticalWarning = &v
	}
	if v, ok := numberAt(nv, "num_err_log_entries"); ok {
		d.ErrorLogEntries = &v
	}
	if v, ok := numberAt(nv, "warning_temp_time"); ok {
		d.WarningTempTimeMin = &v
	}
	if v, ok := numberAt(nv, "critical_comp_time"); ok {
		d.CriticalTempTimeMin = &v
	}
	if v, ok := numberAt(nv, "data_units_read"); ok {
		d.DataUnitsRead = &v
	}
	if v, ok := numberAt(nv, "data_units_written"); ok {
		d.DataUnitsWritten = &v
	}
	if v, ok := numberAt(nv, "host_reads"); ok {
		d.HostReadCommands = &v
	}
	if v, ok := numberAt(nv, "host_writes"); ok {
		d.HostWriteCommands = &v
	}
	if v, ok := numberAt(nv, "controller_busy_time"); ok {
		d.ControllerBusyTimeMin = &v
	}
	if raw, ok := nv["temperature_sensors"].([]any); ok {
		for _, item := range raw {
			if v, ok := anyFloat(item); ok && v > 0 {
				d.NVMeTemperatureSensors = append(d.NVMeTemperatureSensors, v)
			}
		}
	}
}

func parseATAAttrs(obj map[string]any, d *Disk) {
	aa, ok := obj["ata_smart_attributes"].(map[string]any)
	if !ok {
		return
	}
	table, ok := aa["table"].([]any)
	if !ok {
		return
	}
	for _, rowAny := range table {
		row, ok := rowAny.(map[string]any)
		if !ok {
			continue
		}
		id, ok := numberAt(row, "id")
		if !ok {
			continue
		}
		attr := SMARTAttribute{ID: id}
		attr.Name, _ = stringAt(row, "name")
		if v, ok := numberAt(row, "value"); ok {
			attr.Value = &v
		}
		if v, ok := numberAt(row, "worst"); ok {
			attr.Worst = &v
		}
		if v, ok := numberAt(row, "thresh"); ok {
			attr.Threshold = &v
		}
		attr.WhenFailed, _ = stringAt(row, "when_failed")
		if flags, ok := row["flags"].(map[string]any); ok {
			attr.Flags, _ = stringAt(flags, "string")
		}
		if raw, ok := row["raw"].(map[string]any); ok {
			if v, ok := numberAt(raw, "value"); ok {
				attr.RawValue = &v
			}
			attr.RawString, _ = stringAt(raw, "string")
		}
		d.SMARTAttributes = append(d.SMARTAttributes, attr)

		if attr.RawValue == nil {
			continue
		}
		val := *attr.RawValue
		switch id {
		case 5:
			d.ReallocatedSectors = &val
		case 9:
			if d.PowerOnHours == nil {
				d.PowerOnHours = &val
			}
		case 12:
			if d.PowerCycles == nil {
				d.PowerCycles = &val
			}
		case 187:
			d.ReportedUncorrectable = &val
		case 188:
			d.CommandTimeouts = &val
		case 196:
			d.ReallocationEvents = &val
		case 197:
			d.PendingSectors = &val
		case 198:
			d.OfflineUncorrectable = &val
		case 199:
			d.UDMACRCErrors = &val
		}
	}
}

func parseWWN(obj map[string]any) string {
	wwn, ok := obj["wwn"].(map[string]any)
	if !ok {
		return ""
	}
	naa, nok := numberAt(wwn, "naa")
	oui, ook := numberAt(wwn, "oui")
	id, iok := numberAt(wwn, "id")
	if nok && ook && iok {
		return fmt.Sprintf("%x-%06x-%x", naa, oui, id)
	}
	return ""
}

func anyFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	default:
		return 0, false
	}
}

func stringAt(m map[string]any, k string) (string, bool) {
	v, ok := m[k]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return strings.TrimSpace(s), true
}

func attachDiskStorage(disks []Disk, filesystems []Filesystem) {
	byMount := map[string]Filesystem{}
	for _, fs := range filesystems {
		byMount[fs.Mountpoint] = fs
	}
	for i := range disks {
		var total, used, free uint64
		for _, mp := range disks[i].Mountpoints {
			if fs, ok := byMount[mp]; ok {
				total += fs.TotalBytes
				used += fs.UsedBytes
				free += fs.AvailableBytes
			}
		}
		if total > 0 {
			p := round1(pct(used, used+free))
			disks[i].StorageTotalBytes = &total
			disks[i].StorageUsedBytes = &used
			disks[i].StorageFreeBytes = &free
			disks[i].StorageUsedPercent = &p
		}
	}
}

func readCPUTemperatures() (*float64, string, string, []TemperatureSensor) {
	paths, _ := filepath.Glob("/sys/class/hwmon/hwmon*/temp*_input")
	sensors := []TemperatureSensor{}
	bestPriority := -1
	var best *float64
	bestSource := ""
	bestLabel := ""

	for _, p := range paths {
		base := strings.TrimSuffix(p, "_input")
		labelBytes, _ := os.ReadFile(base + "_label")
		label := strings.TrimSpace(string(labelBytes))
		nameBytes, _ := os.ReadFile(filepath.Join(filepath.Dir(p), "name"))
		name := strings.TrimSpace(string(nameBytes))
		sensorType, priority, ok := classifyCPUTemperatureSensor(name, label)
		if !ok {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		mv, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil {
			continue
		}
		v := mv / 1000.0
		if v < -20 || v > 150 {
			continue
		}
		sensors = append(sensors, TemperatureSensor{Type: sensorType, Source: name, Label: label, TemperatureC: round1(v)})
		if priority > bestPriority {
			x := round1(v)
			best = &x
			bestPriority = priority
			bestSource = name
			bestLabel = label
		}
	}

	sort.SliceStable(sensors, func(i, j int) bool {
		if sensors[i].Source != sensors[j].Source {
			return sensors[i].Source < sensors[j].Source
		}
		return sensors[i].Label < sensors[j].Label
	})
	return best, bestSource, bestLabel, sensors
}

func classifyCPUTemperatureSensor(source, label string) (string, int, bool) {
	s := strings.ToLower(strings.TrimSpace(source))
	l := strings.ToLower(strings.TrimSpace(label))

	switch {
	case strings.Contains(s, "coretemp"):
		if strings.Contains(l, "package") {
			return "cpu_package", 100, true
		}
		if strings.Contains(l, "core") {
			return "cpu_core", 60, true
		}
		return "cpu", 50, true
	case strings.Contains(s, "k10temp"), strings.Contains(s, "zenpower"):
		if strings.Contains(l, "tdie") {
			return "cpu_die", 100, true
		}
		if strings.Contains(l, "tctl") {
			return "cpu_control", 95, true
		}
		if strings.Contains(l, "tccd") {
			return "cpu_ccd", 60, true
		}
		return "cpu", 50, true
	case strings.Contains(s, "x86_pkg_temp"):
		return "cpu_package", 100, true
	case strings.Contains(s, "cpu_thermal"):
		return "cpu_package", 90, true
	case strings.Contains(s, "soc_thermal"):
		return "soc", 40, true
	default:
		return "", 0, false
	}
}

func appendHealthHistory(dir string, snap Snapshot) error {
	return appendDailyJSONLHistory(dir, "health", snap, snap.Timestamp)
}

func appendFastHistory(dir string, snap FastSnapshot) error {
	b, err := marshalFastHistorySnapshot(snap)
	if err != nil {
		return err
	}
	return appendDailyJSONLBytes(dir, "fast", b, snap.Timestamp)
}

func marshalFastHistorySnapshot(snap FastSnapshot) ([]byte, error) {
	b, err := json.Marshal(snap)
	if err != nil {
		return nil, err
	}
	var obj map[string]any
	if err := json.Unmarshal(b, &obj); err != nil {
		return nil, err
	}
	detailed := snap.DetailLevel == "detailed"
	if memory, ok := obj["memory"].(map[string]any); ok {
		if detailed {
			memory["free_bytes"] = snap.Memory.FreeBytes
			memory["cached_bytes"] = snap.Memory.CachedBytes
			memory["buffers_bytes"] = snap.Memory.BuffersBytes
			memory["swap_free_bytes"] = snap.Memory.SwapFreeBytes
		} else {
			delete(memory, "free_bytes")
			delete(memory, "cached_bytes")
			delete(memory, "buffers_bytes")
			delete(memory, "swap_free_bytes")
		}
	}
	if filesystems, ok := obj["filesystems"].([]any); ok {
		for i, raw := range filesystems {
			if i >= len(snap.Filesystems) {
				break
			}
			if fs, ok := raw.(map[string]any); ok {
				if detailed {
					fs["free_bytes"] = snap.Filesystems[i].FreeBytes
				} else {
					delete(fs, "free_bytes")
				}
			}
		}
	}
	if ios, ok := obj["disk_io"].([]any); ok {
		for i, raw := range ios {
			if i >= len(snap.DiskIO) {
				break
			}
			if ioObj, ok := raw.(map[string]any); ok {
				if detailed {
					ioObj["reads_completed"] = snap.DiskIO[i].Reads
					ioObj["writes_completed"] = snap.DiskIO[i].Writes
					ioObj["read_time_ms"] = snap.DiskIO[i].ReadTimeMS
					ioObj["write_time_ms"] = snap.DiskIO[i].WriteTimeMS
					ioObj["io_in_progress"] = snap.DiskIO[i].IOInProgress
					ioObj["weighted_io_time_ms"] = snap.DiskIO[i].WeightedIOTimeMS
				} else {
					for _, k := range []string{"reads_completed", "writes_completed", "read_time_ms", "write_time_ms", "io_in_progress", "weighted_io_time_ms"} {
						delete(ioObj, k)
					}
				}
			}
		}
	}
	if nets, ok := obj["network"].([]any); ok {
		for i, raw := range nets {
			if i >= len(snap.Network) {
				break
			}
			if nObj, ok := raw.(map[string]any); ok {
				if detailed {
					nObj["rx_packets"] = snap.Network[i].RXPackets
					nObj["tx_packets"] = snap.Network[i].TXPackets
				} else {
					for _, k := range []string{"carrier", "speed_mbps", "mtu", "rx_packets", "tx_packets"} {
						delete(nObj, k)
					}
				}
			}
		}
	}
	if detailed {
		if _, ok := obj["journal_events"]; !ok {
			obj["journal_events"] = []any{}
		}
	} else {
		delete(obj, "journal_events")
		delete(obj, "journal_error")
	}
	return json.Marshal(obj)
}

func appendDailyJSONLBytes(dir, prefix string, b []byte, ts time.Time) error {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.jsonl", prefix, ts.Format("2006-01-02")))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return err
	}
	if _, err = f.Write(append(b, '\n')); err != nil {
		_ = f.Close()
		return err
	}
	cerr := f.Close()
	if cerr != nil {
		return cerr
	}
	cleanupDailyHistory(dir, prefix, ts.Add(-48*time.Hour))
	return nil
}

func appendDailyJSONLHistory(dir, prefix string, value any, ts time.Time) error {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.jsonl", prefix, ts.Format("2006-01-02")))
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0640)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	err = enc.Encode(value)
	cerr := f.Close()
	if err != nil {
		return err
	}
	if cerr != nil {
		return cerr
	}
	cleanupDailyHistory(dir, prefix, ts.Add(-48*time.Hour))
	return nil
}

func cleanupDailyHistory(dir, prefix string, before time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, prefix+"-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		datePart := strings.TrimSuffix(strings.TrimPrefix(name, prefix+"-"), ".jsonl")
		d, err := time.ParseInLocation("2006-01-02", datePart, time.Local)
		if err == nil && d.Before(time.Date(before.Year(), before.Month(), before.Day(), 0, 0, 0, 0, before.Location())) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func historyFiles(dir, prefix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	paths := make([]string, 0, len(entries)+1)
	legacy := filepath.Join(dir, prefix+".jsonl")
	if st, err := os.Stat(legacy); err == nil && st.Mode().IsRegular() {
		paths = append(paths, legacy)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, prefix+"-") && strings.HasSuffix(name, ".jsonl") {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	sort.Strings(paths)
	return paths, nil
}

func scanHistoryFiles(dir, prefix string, fn func([]byte)) error {
	paths, err := historyFiles(dir, prefix)
	if err != nil {
		return err
	}
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		s := bufio.NewScanner(f)
		s.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for s.Scan() {
			line := append([]byte(nil), s.Bytes()...)
			fn(line)
		}
		err = s.Err()
		_ = f.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

type seriesStats struct {
	min, max, sum float64
	n             int
}

func (s *seriesStats) add(v float64) {
	if s.n == 0 || v < s.min {
		s.min = v
	}
	if s.n == 0 || v > s.max {
		s.max = v
	}
	s.sum += v
	s.n++
}
func (s seriesStats) avg() float64 {
	if s.n == 0 {
		return 0
	}
	return s.sum / float64(s.n)
}

type counterRange struct {
	set         bool
	first, last uint64
}

func (r *counterRange) add(v uint64) {
	if !r.set {
		r.first = v
		r.set = true
	}
	r.last = v
}

func (r counterRange) delta() (uint64, bool) {
	if !r.set || r.last < r.first {
		return 0, false
	}
	return r.last - r.first, true
}

type floatRange struct {
	set         bool
	first, last float64
}

func (r *floatRange) add(v float64) {
	if !r.set {
		r.first = v
		r.set = true
	}
	r.last = v
}

type diskHistoryStats struct {
	Name              string
	Model             string
	Serial            string
	Kind              string
	Temperature       seriesStats
	PowerOnHours      counterRange
	PowerCycles       counterRange
	UnsafeShutdowns   counterRange
	MediaErrors       counterRange
	CriticalWarning   counterRange
	ErrorLogEntries   counterRange
	WarningTempTime   counterRange
	CriticalTempTime  counterRange
	DataUnitsRead     counterRange
	DataUnitsWritten  counterRange
	PercentageUsed    floatRange
	AvailableSparePct floatRange
}

type ioHistoryStats struct {
	ReadBytes        counterRange
	WriteBytes       counterRange
	Reads            counterRange
	Writes           counterRange
	ReadTimeMS       counterRange
	WriteTimeMS      counterRange
	IOTimeMS         counterRange
	WeightedIOTimeMS counterRange
}

type netHistoryStats struct {
	RXBytes   counterRange
	TXBytes   counterRange
	RXPackets counterRange
	TXPackets counterRange
	RXErrors  counterRange
	TXErrors  counterRange
	RXDropped counterRange
	TXDropped counterRange
}

func printHistorySummary(dir string) error {
	cutoff := time.Now().Add(-24 * time.Hour)
	var cpu, cpuTemp, mem, swap, load1 seriesStats
	fsStats := map[string]*seriesStats{}
	ioStats := map[string]*ioHistoryStats{}
	netStats := map[string]*netHistoryStats{}
	fastSamples := 0
	var fastFirst, fastLast time.Time

	if err := scanHistoryFiles(dir, "fast", func(line []byte) {
		var snap FastSnapshot
		if json.Unmarshal(line, &snap) != nil || snap.Timestamp.Before(cutoff) {
			return
		}
		if fastSamples == 0 || snap.Timestamp.Before(fastFirst) {
			fastFirst = snap.Timestamp
		}
		if snap.Timestamp.After(fastLast) {
			fastLast = snap.Timestamp
		}
		fastSamples++
		cpu.add(snap.CPU.UsagePercent)
		load1.add(snap.CPU.Load1)
		if snap.CPU.TemperatureC != nil {
			cpuTemp.add(*snap.CPU.TemperatureC)
		}
		mem.add(snap.Memory.UsedPercent)
		swap.add(snap.Memory.SwapUsedPct)
		for _, x := range snap.Filesystems {
			st := fsStats[x.Mountpoint]
			if st == nil {
				st = &seriesStats{}
				fsStats[x.Mountpoint] = st
			}
			st.add(x.UsedPercent)
		}
		detailedSample := snap.DetailLevel == "detailed"
		for _, x := range snap.DiskIO {
			st := ioStats[x.Name]
			if st == nil {
				st = &ioHistoryStats{}
				ioStats[x.Name] = st
			}
			st.ReadBytes.add(x.ReadBytes)
			st.WriteBytes.add(x.WriteBytes)
			st.IOTimeMS.add(x.IOTimeMS)
			if detailedSample {
				st.Reads.add(x.Reads)
				st.Writes.add(x.Writes)
				st.ReadTimeMS.add(x.ReadTimeMS)
				st.WriteTimeMS.add(x.WriteTimeMS)
				st.WeightedIOTimeMS.add(x.WeightedIOTimeMS)
			}
		}
		for _, x := range snap.Network {
			st := netStats[x.Interface]
			if st == nil {
				st = &netHistoryStats{}
				netStats[x.Interface] = st
			}
			st.RXBytes.add(x.RXBytes)
			st.TXBytes.add(x.TXBytes)
			if detailedSample {
				st.RXPackets.add(x.RXPackets)
				st.TXPackets.add(x.TXPackets)
			}
			st.RXErrors.add(x.RXErrors)
			st.TXErrors.add(x.TXErrors)
			st.RXDropped.add(x.RXDropped)
			st.TXDropped.add(x.TXDropped)
		}
	}); err != nil {
		return err
	}

	healthSamples := 0
	var healthFirst, healthLast time.Time
	disks := map[string]*diskHistoryStats{}
	if err := scanHistoryFiles(dir, "health", func(line []byte) {
		var snap Snapshot
		if json.Unmarshal(line, &snap) != nil || snap.Timestamp.Before(cutoff) {
			return
		}
		if healthSamples == 0 || snap.Timestamp.Before(healthFirst) {
			healthFirst = snap.Timestamp
		}
		if snap.Timestamp.After(healthLast) {
			healthLast = snap.Timestamp
		}
		healthSamples++

		// Fallback für alte Installationen: Solange noch keine 1-Minuten-Datei
		// existiert, können die Health-Snapshots die Systemtrendwerte speisen.
		if fastSamples == 0 {
			if healthSamples == 1 {
				fastFirst = snap.Timestamp
			}
			fastLast = snap.Timestamp
			cpu.add(snap.CPU.UsagePercent)
			load1.add(snap.CPU.Load1)
			if snap.CPU.TemperatureC != nil {
				cpuTemp.add(*snap.CPU.TemperatureC)
			}
			mem.add(snap.Memory.UsedPercent)
			swap.add(snap.Memory.SwapUsedPct)
			for _, x := range snap.Filesystems {
				st := fsStats[x.Mountpoint]
				if st == nil {
					st = &seriesStats{}
					fsStats[x.Mountpoint] = st
				}
				st.add(x.UsedPercent)
			}
		}

		for _, d := range snap.Disks {
			key := diskHistoryKey(d)
			st := disks[key]
			if st == nil {
				st = &diskHistoryStats{Name: d.Name, Model: strings.TrimSpace(strings.Join([]string{d.Vendor, d.Model}, " ")), Serial: d.Serial, Kind: d.Kind}
				disks[key] = st
			}
			if d.TemperatureC != nil {
				st.Temperature.add(*d.TemperatureC)
			}
			if d.PowerOnHours != nil {
				st.PowerOnHours.add(*d.PowerOnHours)
			}
			if d.PowerCycles != nil {
				st.PowerCycles.add(*d.PowerCycles)
			}
			if d.UnsafeShutdowns != nil {
				st.UnsafeShutdowns.add(*d.UnsafeShutdowns)
			}
			if d.MediaErrors != nil {
				st.MediaErrors.add(*d.MediaErrors)
			}
			if d.CriticalWarning != nil {
				st.CriticalWarning.add(*d.CriticalWarning)
			}
			if d.ErrorLogEntries != nil {
				st.ErrorLogEntries.add(*d.ErrorLogEntries)
			}
			if d.WarningTempTimeMin != nil {
				st.WarningTempTime.add(*d.WarningTempTimeMin)
			}
			if d.CriticalTempTimeMin != nil {
				st.CriticalTempTime.add(*d.CriticalTempTimeMin)
			}
			if d.DataUnitsRead != nil {
				st.DataUnitsRead.add(*d.DataUnitsRead)
			}
			if d.DataUnitsWritten != nil {
				st.DataUnitsWritten.add(*d.DataUnitsWritten)
			}
			if d.PercentageUsed != nil {
				st.PercentageUsed.add(*d.PercentageUsed)
			}
			if d.AvailableSparePct != nil {
				st.AvailableSparePct.add(*d.AvailableSparePct)
			}
		}
	}); err != nil {
		return err
	}

	if fastSamples == 0 && healthSamples == 0 {
		return errors.New("keine Messwerte der letzten 24 Stunden vorhanden; zuerst --record-fast/--record-health ausführen oder den systemd-Scheduler aktivieren")
	}

	fmt.Printf("WS.ITTC Linux Agent v%s – 24-STUNDEN-MESSWERTE\n", version)
	if fastSamples > 0 {
		fmt.Printf("Systemmessungen: %d | %s bis %s\n", fastSamples, fastFirst.Format("02.01. 15:04"), fastLast.Format("02.01. 15:04"))
	} else if healthSamples > 0 {
		fmt.Printf("Systemmessungen: noch keine Systemhistorie | Fallback aus Health-Snapshots\n")
	}
	if healthSamples > 0 {
		fmt.Printf("Health-Snapshots: %d | %s bis %s\n", healthSamples, healthFirst.Format("02.01. 15:04"), healthLast.Format("02.01. 15:04"))
	} else {
		fmt.Println("Health-Snapshots: 0 | SMART/NVMe-Trend noch nicht verfügbar")
	}

	fmt.Println("\nSystem:")
	if cpu.n > 0 {
		fmt.Printf("  CPU-Auslastung:  min %5.1f %% | Ø %5.1f %% | max %5.1f %%\n", cpu.min, cpu.avg(), cpu.max)
	}
	if load1.n > 0 {
		fmt.Printf("  Load (1 min):    min %5.2f   | Ø %5.2f   | max %5.2f\n", load1.min, load1.avg(), load1.max)
	}
	if cpuTemp.n > 0 {
		fmt.Printf("  CPU-Temperatur:  min %5.1f °C | Ø %5.1f °C | max %5.1f °C\n", cpuTemp.min, cpuTemp.avg(), cpuTemp.max)
	}
	if mem.n > 0 {
		fmt.Printf("  RAM:             min %5.1f %% | Ø %5.1f %% | max %5.1f %%\n", mem.min, mem.avg(), mem.max)
	}
	if swap.n > 0 {
		fmt.Printf("  Swap:            min %5.1f %% | Ø %5.1f %% | max %5.1f %%\n", swap.min, swap.avg(), swap.max)
	}

	if len(fsStats) > 0 {
		fmt.Println("\nSpeicherbelegung:")
		for _, k := range sortedKeys(fsStats) {
			st := fsStats[k]
			fmt.Printf("  %-18s min %5.1f %% | Ø %5.1f %% | max %5.1f %%\n", k, st.min, st.avg(), st.max)
		}
	}

	if len(ioStats) > 0 {
		fmt.Println("\nDatenträger-I/O im Messzeitraum:")
		keys := make([]string, 0, len(ioStats))
		for k := range ioStats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st := ioStats[k]
			rb, rok := st.ReadBytes.delta()
			wb, wok := st.WriteBytes.delta()
			reads, _ := st.Reads.delta()
			writes, _ := st.Writes.delta()
			rms, _ := st.ReadTimeMS.delta()
			wms, _ := st.WriteTimeMS.delta()
			ioms, _ := st.IOTimeMS.delta()
			weighted, _ := st.WeightedIOTimeMS.delta()
			if rok && wok {
				fmt.Printf("  /dev/%-12s gelesen %10s | geschrieben %10s | Reads/Writes %d/%d | Read/Write-Zeit %d/%d ms | I/O %d ms | gewichtet %d ms\n", k, humanBytes(rb), humanBytes(wb), reads, writes, rms, wms, ioms, weighted)
			}
		}
	}

	if len(netStats) > 0 {
		fmt.Println("\nNetzwerk im Messzeitraum:")
		keys := make([]string, 0, len(netStats))
		for k := range netStats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st := netStats[k]
			rx, rxok := st.RXBytes.delta()
			tx, txok := st.TXBytes.delta()
			rxpk, _ := st.RXPackets.delta()
			txpk, _ := st.TXPackets.delta()
			rxerr, _ := st.RXErrors.delta()
			txerr, _ := st.TXErrors.delta()
			rxdrop, _ := st.RXDropped.delta()
			txdrop, _ := st.TXDropped.delta()
			if rxok && txok {
				fmt.Printf("  %-14s RX %10s / %d Pakete | TX %10s / %d Pakete | Fehler RX/TX %d/%d | Drops RX/TX %d/%d\n", k, humanBytes(rx), rxpk, humanBytes(tx), txpk, rxerr, txerr, rxdrop, txdrop)
			}
		}
	}

	if len(disks) > 0 {
		fmt.Println("\nDatenträger-Messwerte:")
		keys := make([]string, 0, len(disks))
		for k := range disks {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st := disks[k]
			model := st.Model
			if model == "" {
				model = st.Name
			}
			fmt.Printf("\n  ┌─ %s · /dev/%s\n", model, st.Name)
			if st.Serial != "" {
				fmt.Printf("  │  S/N %s\n", st.Serial)
			}
			if st.Temperature.n > 0 {
				fmt.Printf("  │  Temperatur: min %.0f °C | Ø %.1f °C | max %.0f °C\n", st.Temperature.min, st.Temperature.avg(), st.Temperature.max)
			}
			printCounterTrend("Betriebsstunden", st.PowerOnHours, "h")
			printCounterTrend("Einschaltungen", st.PowerCycles, "")
			printCounterTrend("Unsafe Shutdowns", st.UnsafeShutdowns, "")
			printCounterTrend("Medienfehler", st.MediaErrors, "")
			printCounterTrend("Error-Log-Einträge", st.ErrorLogEntries, "")
			printCounterTrend("Warn-Temperaturzeit", st.WarningTempTime, "min")
			printCounterTrend("Kritische Temperaturzeit", st.CriticalTempTime, "min")
			if st.PercentageUsed.set {
				fmt.Printf("  │  Percentage Used: %.0f %% → %.0f %%\n", st.PercentageUsed.first, st.PercentageUsed.last)
			}
			if st.AvailableSparePct.set {
				fmt.Printf("  │  Available Spare: %.0f %% → %.0f %%\n", st.AvailableSparePct.first, st.AvailableSparePct.last)
			}
			if d, ok := st.DataUnitsRead.delta(); ok {
				fmt.Printf("  │  NVMe gelesen: +%s\n", humanNVMeDataUnits(d))
			}
			if d, ok := st.DataUnitsWritten.delta(); ok {
				fmt.Printf("  │  NVMe geschrieben: +%s\n", humanNVMeDataUnits(d))
			}
			fmt.Println("  └─ Rohwerte; fachliche Bewertung erfolgt zentral in WS.ITTC")
		}
	}

	if fastSamples < 10 && healthSamples < 2 {
		fmt.Println("Hinweis: Für eine belastbare 24h-Auswertung erst mehrere Messpunkte sammeln lassen.")
	}
	return nil
}

func diskHistoryKey(d Disk) string {
	if d.Serial != "" {
		return d.Serial
	}
	if d.Path != "" {
		return d.Path
	}
	return d.Name
}

func printCounterTrend(labelText string, r counterRange, suffix string) {
	if !r.set {
		return
	}
	delta, ok := r.delta()
	if !ok {
		fmt.Printf("  │  %s: %d → %d (Zähler zurückgesetzt)\n", labelText, r.first, r.last)
		return
	}
	unit := ""
	if suffix != "" {
		unit = " " + suffix
	}
	fmt.Printf("  │  %s: %d%s → %d%s | +%d%s\n", labelText, r.first, unit, r.last, unit, delta, unit)
}

func humanNVMeDataUnits(units uint64) string {
	// NVMe Data Units Read/Written werden in 1000 * 512 Byte angegeben.
	bytes := float64(units) * 512000.0
	return humanBytesFloat(bytes)
}

func humanBytesFloat(v float64) string {
	const u = 1024.0
	if v >= u*u*u*u {
		return fmt.Sprintf("%.2f TiB", v/(u*u*u*u))
	}
	if v >= u*u*u {
		return fmt.Sprintf("%.2f GiB", v/(u*u*u))
	}
	if v >= u*u {
		return fmt.Sprintf("%.2f MiB", v/(u*u))
	}
	if v >= u {
		return fmt.Sprintf("%.2f KiB", v/u)
	}
	return fmt.Sprintf("%.0f B", v)
}

func sortedKeys(m map[string]*seriesStats) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func printHuman(s Snapshot, technical bool) {
	fmt.Printf("WS.ITTC Linux Agent v%s\n", s.Version)
	fmt.Printf("Zeit: %s | Host: %s\n", s.Timestamp.Format("02.01.2006 15:04:05"), s.Hostname)
	osname := s.OS.PrettyName
	if osname == "" {
		osname = s.OS.Name
	}
	fmt.Printf("System: %s | Kernel %s | %s\n", osname, s.OS.Kernel, s.OS.Arch)
	fmt.Println("Messmodus: Rohdaten – fachliche Bewertung erfolgt zentral in WS.ITTC")
	fmt.Printf("CPU:        %5.1f %% | Load %.2f / %.2f / %.2f | %d logische CPUs", s.CPU.UsagePercent, s.CPU.Load1, s.CPU.Load5, s.CPU.Load15, s.CPU.Cores)
	if s.CPU.FrequencyMHz != nil {
		fmt.Printf(" | Ø %.0f MHz", *s.CPU.FrequencyMHz)
	}
	fmt.Printf(" | Temp %s", fmtFloatPtr(s.CPU.TemperatureC, "%.1f °C"))
	if s.CPU.TemperatureC != nil && s.CPU.TemperatureSource != "" {
		fmt.Printf(" | Sensor %s", s.CPU.TemperatureSource)
		if s.CPU.TemperatureLabel != "" {
			fmt.Printf(" / %s", s.CPU.TemperatureLabel)
		}
	}
	fmt.Println()
	if technical && len(s.CPU.TemperatureSensors) > 0 {
		for _, sensor := range s.CPU.TemperatureSensors {
			fmt.Printf("           Sensor: %-12s | %-10s | %-18s | %.1f °C\n", sensor.Type, sensor.Source, sensor.Label, sensor.TemperatureC)
		}
	}
	fmt.Printf("RAM:        %5.1f %% | %s belegt | %s verfügbar | Cache %s | Buffer %s\n", s.Memory.UsedPercent, humanBytes(s.Memory.UsedBytes), humanBytes(s.Memory.AvailableBytes), humanBytes(s.Memory.CachedBytes), humanBytes(s.Memory.BuffersBytes))
	fmt.Printf("Swap:       %5.1f %% | %s belegt | %s frei | %s gesamt\n", s.Memory.SwapUsedPct, humanBytes(s.Memory.SwapUsedBytes), humanBytes(s.Memory.SwapFreeBytes), humanBytes(s.Memory.SwapTotalBytes))
	fmt.Printf("Uptime:      %s\n", s.Uptime.Human)

	printHardware(s.Hardware)

	fmt.Println("\nDateisysteme:")
	if len(s.Filesystems) == 0 {
		fmt.Println("  Keine auswertbaren Dateisysteme gefunden.")
	}
	for _, fs := range s.Filesystems {
		fmt.Printf("  %-18s %5.1f %% belegt | %s verfügbar / %s | %s (%s)\n", fs.Mountpoint, fs.UsedPercent, humanBytes(fs.AvailableBytes), humanBytes(fs.TotalBytes), fs.Device, fs.FSType)
		if technical && fs.FreeBytes != fs.AvailableBytes {
			fmt.Printf("    Roh frei: %s | für Benutzer verfügbar: %s\n", humanBytes(fs.FreeBytes), humanBytes(fs.AvailableBytes))
		}
	}

	fmt.Println("\nDisk-I/O (kumulative Kernel-Zähler):")
	if len(s.DiskIO) == 0 {
		fmt.Println("  Keine Disk-I/O-Zähler gefunden.")
	}
	for _, io := range s.DiskIO {
		fmt.Printf("  %-12s gelesen %s | geschrieben %s | Reads %d | Writes %d | I/O-Zeit %d ms\n", io.Name, humanBytes(io.ReadBytes), humanBytes(io.WriteBytes), io.Reads, io.Writes, io.IOTimeMS)
		if technical {
			fmt.Printf("    Read-Zeit %d ms | Write-Zeit %d ms | aktiv %d | gewichtete I/O-Zeit %d ms\n", io.ReadTimeMS, io.WriteTimeMS, io.IOInProgress, io.WeightedIOTimeMS)
		}
	}

	fmt.Println("\nNetzwerk (kumulative Kernel-Zähler):")
	if len(s.Network) == 0 {
		fmt.Println("  Keine Netzwerkinterfaces gefunden.")
	}
	for _, n := range s.Network {
		fmt.Printf("  %-12s Status %s", n.Interface, firstNonEmpty(n.State, "unbekannt"))
		if n.SpeedMbps != nil {
			fmt.Printf(" | %d Mbit/s", *n.SpeedMbps)
		}
		if n.MAC != "" {
			fmt.Printf(" | MAC %s", n.MAC)
		}
		fmt.Printf(" | RX %s / %d Pakete | TX %s / %d Pakete\n", humanBytes(n.RXBytes), n.RXPackets, humanBytes(n.TXBytes), n.TXPackets)
		if technical {
			fmt.Printf("    RX Fehler %d / Drops %d | TX Fehler %d / Drops %d", n.RXErrors, n.RXDropped, n.TXErrors, n.TXDropped)
			if n.MTU != nil {
				fmt.Printf(" | MTU %d", *n.MTU)
			}
			if n.Carrier != nil {
				fmt.Printf(" | Carrier %t", *n.Carrier)
			}
			fmt.Println()
		}
	}

	fmt.Println("\nPhysische Datenträger:")
	if len(s.Disks) == 0 {
		fmt.Println("  Keine physischen Datenträger über lsblk gefunden.")
	}
	for i, d := range s.Disks {
		model := strings.TrimSpace(strings.Join([]string{d.Vendor, d.Model}, " "))
		if model == "" {
			model = "Modell nicht verfügbar"
		}
		fmt.Printf("\n  ┌─ Datenträger %d/%d · %s · %s\n", i+1, len(s.Disks), strings.ToUpper(d.Kind), d.Path)
		fmt.Printf("  │  Modell: %s", model)
		if d.Serial != "" {
			fmt.Printf(" | S/N %s", d.Serial)
		}
		if d.Firmware != "" {
			fmt.Printf(" | Firmware %s", d.Firmware)
		}
		fmt.Println()
		fmt.Printf("  │  Kapazität: %s", humanBytes(d.CapacityBytes))
		if len(d.Mountpoints) > 0 {
			fmt.Printf(" | Mounts: %s", strings.Join(d.Mountpoints, ", "))
		}
		fmt.Println()
		if d.StorageTotalBytes != nil {
			fmt.Printf("  │  Speicher: %.1f %% belegt | %s belegt | %s frei | %s nutzbar\n", *d.StorageUsedPercent, humanBytes(*d.StorageUsedBytes), humanBytes(*d.StorageFreeBytes), humanBytes(*d.StorageTotalBytes))
		} else {
			fmt.Println("  │  Speicher: Belegt/Frei nicht berechenbar – kein Dateisystem dieses Datenträgers ist gemountet")
			fmt.Println("  │  Info: Datenträger ist nicht eingehängt; Hardwarewerte werden trotzdem erfasst")
		}

		smartText := "nicht vollständig verfügbar"
		if d.SMARTPassed != nil {
			if *d.SMARTPassed {
				smartText = "PASSED"
			} else {
				smartText = "FAILED"
			}
		}
		fmt.Printf("  │  SMART-Rohdaten: Status %s | Temperatur %s", smartText, fmtFloatPtr(d.TemperatureC, "%.0f °C"))
		if d.PercentageUsed != nil {
			fmt.Printf(" | Percentage Used %s", fmtFloatPtr(d.PercentageUsed, "%.0f %%"))
		}
		if d.AvailableSparePct != nil {
			fmt.Printf(" | Available Spare %s", fmtFloatPtr(d.AvailableSparePct, "%.0f %%"))
		}
		if d.AvailableSpareThreshold != nil {
			fmt.Printf(" | Spare Threshold %s", fmtFloatPtr(d.AvailableSpareThreshold, "%.0f %%"))
		}
		fmt.Println()

		fmt.Printf("  │  Nutzung: %s Betriebsstunden | %s Einschaltungen", fmtUintPtr(d.PowerOnHours), fmtUintPtr(d.PowerCycles))
		if d.PowerOnHours != nil {
			fmt.Printf(" | Laufzeit %s", humanPowerOnHours(*d.PowerOnHours))
		}
		fmt.Println()

		if d.Kind == "nvme" || d.UnsafeShutdowns != nil || d.MediaErrors != nil {
			fmt.Printf("  │  Fehlerdaten: Unsafe Shutdowns %s | Medienfehler %s", fmtUintPtr(d.UnsafeShutdowns), fmtUintPtr(d.MediaErrors))
			if d.ErrorLogEntries != nil {
				fmt.Printf(" | Error-Log %s", fmtUintPtr(d.ErrorLogEntries))
			}
			fmt.Println()
		}
		if d.CriticalWarning != nil || d.WarningTempTimeMin != nil || d.CriticalTempTimeMin != nil {
			fmt.Printf("  │  NVMe-Health: Critical Warning %s", fmtUintPtr(d.CriticalWarning))
			if d.WarningTempTimeMin != nil {
				fmt.Printf(" | Warn-Temp-Zeit %s min", fmtUintPtr(d.WarningTempTimeMin))
			}
			if d.CriticalTempTimeMin != nil {
				fmt.Printf(" | Krit.-Temp-Zeit %s min", fmtUintPtr(d.CriticalTempTimeMin))
			}
			fmt.Println()
		}
		if d.DataUnitsRead != nil || d.DataUnitsWritten != nil {
			fmt.Printf("  │  Datenmenge: gelesen %s | geschrieben %s\n", fmtNVMeUnitsPtr(d.DataUnitsRead), fmtNVMeUnitsPtr(d.DataUnitsWritten))
		}
		if d.HostReadCommands != nil || d.HostWriteCommands != nil || d.ControllerBusyTimeMin != nil {
			fmt.Printf("  │  NVMe-Zähler: Host Reads %s | Host Writes %s | Controller Busy %s min\n", fmtUintPtr(d.HostReadCommands), fmtUintPtr(d.HostWriteCommands), fmtUintPtr(d.ControllerBusyTimeMin))
		}
		if len(d.NVMeTemperatureSensors) > 0 {
			parts := make([]string, 0, len(d.NVMeTemperatureSensors))
			for i, temp := range d.NVMeTemperatureSensors {
				parts = append(parts, fmt.Sprintf("Sensor %d %.0f °C", i+1, temp))
			}
			fmt.Printf("  │  NVMe-Temperatursensoren: %s\n", strings.Join(parts, " | "))
		}
		if d.ReallocatedSectors != nil || d.PendingSectors != nil || d.OfflineUncorrectable != nil || d.ReportedUncorrectable != nil || d.CommandTimeouts != nil || d.ReallocationEvents != nil || d.UDMACRCErrors != nil {
			fmt.Printf("  │  ATA-Fehlerzähler: Reallocated %s | Realloc Events %s | Reported Uncorrectable %s | Command Timeouts %s | Pending %s | Offline Uncorrectable %s | UDMA CRC %s\n", fmtUintPtr(d.ReallocatedSectors), fmtUintPtr(d.ReallocationEvents), fmtUintPtr(d.ReportedUncorrectable), fmtUintPtr(d.CommandTimeouts), fmtUintPtr(d.PendingSectors), fmtUintPtr(d.OfflineUncorrectable), fmtUintPtr(d.UDMACRCErrors))
		}
		if technical && len(d.SMARTAttributes) > 0 {
			fmt.Printf("  │  ATA SMART Attribute: %d Rohattribute erfasst\n", len(d.SMARTAttributes))
			for _, a := range d.SMARTAttributes {
				fmt.Printf("  │    ID %3d | %-28s | Value %s | Worst %s | Threshold %s | Raw %s", a.ID, a.Name, fmtUintPtr(a.Value), fmtUintPtr(a.Worst), fmtUintPtr(a.Threshold), fmtUintPtr(a.RawValue))
				if a.RawString != "" && (a.RawValue == nil || a.RawString != fmt.Sprintf("%d", *a.RawValue)) {
					fmt.Printf(" (%s)", a.RawString)
				}
				fmt.Println()
			}
		}

		fmt.Println("  └─ Rohwerte erfasst; Bewertung erfolgt zentral in WS.ITTC")
	}
	if len(s.Notes) > 0 {
		fmt.Println("\nHinweise:")
		for _, n := range s.Notes {
			fmt.Println(" -", n)
		}
	}

}

func joinVendorModel(vendor, model string) string {
	vendor = strings.TrimSpace(vendor)
	model = strings.TrimSpace(model)
	if vendor == "" {
		return model
	}
	if model == "" {
		return vendor
	}
	if strings.HasPrefix(strings.ToLower(model), strings.ToLower(vendor)+" ") || strings.EqualFold(model, vendor) {
		return model
	}
	return vendor + " " + model
}

func printHardware(hw HardwareInfo) {
	fmt.Println("\nHardware:")
	sysName := joinVendorModel(hw.System.Vendor, hw.System.Product)
	if sysName == "" {
		sysName = "nicht verfügbar"
	}
	fmt.Printf("  Gerät:     %s", sysName)
	if hw.System.Version != "" && !strings.EqualFold(hw.System.Version, hw.System.Product) {
		fmt.Printf(" | Version %s", hw.System.Version)
	}
	fmt.Println()
	board := joinVendorModel(hw.System.BoardVendor, hw.System.BoardName)
	if board != "" {
		fmt.Printf("  Mainboard: %s\n", board)
	}
	bios := strings.TrimSpace(strings.Join([]string{hw.System.BIOSVendor, hw.System.BIOSVersion}, " "))
	if bios != "" {
		fmt.Printf("  BIOS:      %s", bios)
		if hw.System.BIOSDate != "" {
			fmt.Printf(" | %s", hw.System.BIOSDate)
		}
		fmt.Println()
	}

	cpuName := hw.CPU.Model
	if cpuName == "" {
		cpuName = "Modell nicht verfügbar"
	}
	fmt.Printf("  CPU:       %s", cpuName)
	if hw.CPU.PhysicalCores > 0 || hw.CPU.LogicalCPUs > 0 {
		fmt.Printf(" | %d Kerne / %d Threads", hw.CPU.PhysicalCores, hw.CPU.LogicalCPUs)
	}
	if hw.CPU.Sockets > 0 {
		fmt.Printf(" | %d Sockel", hw.CPU.Sockets)
	}
	if hw.CPU.MaxMHz > 0 {
		fmt.Printf(" | max. %.0f MHz", hw.CPU.MaxMHz)
	}
	if hw.CPU.Virtualization != "" {
		fmt.Printf(" | Virtualisierung %s", hw.CPU.Virtualization)
	}
	fmt.Println()

	fmt.Printf("  RAM:       %s", humanBytes(hw.Memory.TotalBytes))
	if len(hw.Memory.Modules) > 0 {
		fmt.Printf(" | %d belegte Module erkannt", len(hw.Memory.Modules))
	}
	fmt.Println()
	for i, m := range hw.Memory.Modules {
		name := firstNonEmpty(m.Locator, m.BankLocator, fmt.Sprintf("DIMM %d", i+1))
		parts := []string{}
		for _, v := range []string{m.Size, m.Type, firstNonEmpty(m.ConfiguredSpeed, m.Speed), m.Manufacturer, m.PartNumber} {
			if strings.TrimSpace(v) != "" {
				parts = append(parts, strings.TrimSpace(v))
			}
		}
		fmt.Printf("    - %s: %s\n", name, strings.Join(parts, " | "))
	}

	fmt.Println("  GPU:")
	if len(hw.GPUs) == 0 {
		fmt.Println("    - nicht erkannt / lspci nicht verfügbar")
	} else {
		for _, g := range hw.GPUs {
			fmt.Printf("    - %s", g.Description)
			if g.Driver != "" {
				fmt.Printf(" | Treiber %s", g.Driver)
			}
			if g.Address != "" {
				fmt.Printf(" | %s", g.Address)
			}
			fmt.Println()
		}
	}
	for _, note := range hw.Notes {
		fmt.Printf("  🔵 Info: %s\n", note)
	}
}

func doctorLine(label, state, detail string) {
	fmt.Printf("%-20s %-4s %s\n", label+":", state, detail)
}

func probeWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0750); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".doctor-*")
	if err != nil {
		return err
	}
	name := f.Name()
	if _, err = f.WriteString("wsittc-doctor\n"); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	_ = os.Remove(name)
	if err != nil {
		return err
	}
	return closeErr
}

func systemctlState(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(string(out)), err
}

func printDoctor(configPath, historyDir, outboxDir, stateDir string) int {
	fmt.Printf("WS.ITTC Linux Agent v%s – Betriebsprüfung\n\n", version)
	failures := 0
	warnings := 0
	if os.Geteuid() == 0 {
		doctorLine("Root-Rechte", "OK", "ja")
	} else {
		doctorLine("Root-Rechte", "WARN", "nein – SMART/DMI können eingeschränkt sein")
		warnings++
	}
	for _, tool := range []struct{ name, hint string }{
		{"lsblk", "util-linux"}, {"smartctl", "smartmontools"}, {"lspci", "pciutils"}, {"dmidecode", "dmidecode"}, {"journalctl", "systemd"},
	} {
		if path, err := exec.LookPath(tool.name); err == nil {
			doctorLine(tool.name, "OK", path)
		} else if tool.name == "smartctl" || tool.name == "lsblk" {
			doctorLine(tool.name, "FAIL", "fehlt – "+tool.hint)
			failures++
		} else {
			doctorLine(tool.name, "WARN", "fehlt – "+tool.hint)
			warnings++
		}
	}
	var cfg AgentConfig
	if _, statErr := os.Stat(configPath); statErr != nil {
		doctorLine("Konfiguration", "FAIL", statErr.Error())
		failures++
	} else if loaded, loadErr := loadAgentConfig(configPath); loadErr != nil {
		doctorLine("Konfiguration", "FAIL", loadErr.Error())
		failures++
	} else {
		cfg = loaded
		doctorLine("Konfiguration", "OK", fmt.Sprintf("%s | System %s | Disk %s", configPath, cfg.SystemInterval, cfg.DiskInterval))
		effective, source, policyErr := effectiveAgentConfig(cfg, stateDir)
		if policyErr != nil {
			doctorLine("Managed Policy", "ERROR", limitedPolicyError(policyErr)+" – lokale Konfiguration aktiv")
			failures++
		} else if source == "lokale config.toml" {
			doctorLine("Managed Policy", "INFO", "keine zentrale Policy empfangen")
			doctorLine("Policy State", "INFO", "noch nicht angelegt")
			doctorLine("Effective Config", "OK", fmt.Sprintf("lokal | System %s | Disk %s", effective.SystemInterval, effective.DiskInterval))
		} else {
			state, stateErr := loadPolicyState(policyPathsFor(stateDir))
			if stateErr != nil {
				doctorLine("Policy State", "ERROR", limitedPolicyError(stateErr))
				failures++
			} else {
				detail := fmt.Sprintf("Version %d", state.AppliedPolicyVersion)
				if state.PendingReport != nil {
					detail += " | Report ausstehend"
				}
				doctorLine("Policy State", "OK", detail)
			}
			doctorLine("Managed Policy", "OK", source)
			doctorLine("Effective Config", "OK", fmt.Sprintf("System %s | Disk %s", effective.SystemInterval, effective.DiskInterval))
		}
		if cfg.TransportEnabled {
			token, tokenErr := readTransportToken(cfg.TransportTokenFile)
			if tokenErr != nil || token == "" {
				doctorLine("Transport", "FAIL", "aktiv, aber Token nicht nutzbar")
				failures++
			} else {
				detail := cfg.TransportEndpoint
				if st, statErr := os.Stat(cfg.TransportTokenFile); statErr == nil && st.Mode().Perm()&0077 != 0 {
					doctorLine("Transport", "WARN", detail+" | Token-Dateirechte sollten 0600 sein")
					warnings++
				} else {
					doctorLine("Transport", "OK", detail)
				}
			}
		} else {
			doctorLine("Transport", "INFO", "deaktiviert – Offline-Pufferung aktiv")
		}
	}
	for _, item := range []struct{ label, dir string }{{"Historie", historyDir}, {"Outbox", outboxDir}, {"Statusverzeichnis", stateDir}} {
		if err := probeWritableDir(item.dir); err != nil {
			doctorLine(item.label, "FAIL", err.Error())
			failures++
		} else {
			doctorLine(item.label, "OK", item.dir+" beschreibbar")
		}
	}
	if valid, invalid, err := verifyOutbox(outboxDir); err != nil {
		doctorLine("Outbox-Inhalt", "FAIL", err.Error())
		failures++
	} else if invalid > 0 {
		doctorLine("Outbox-Inhalt", "WARN", fmt.Sprintf("%d gültig | %d ungültig", valid, invalid))
		warnings++
	} else {
		doctorLine("Outbox-Inhalt", "OK", fmt.Sprintf("%d gültige Nachricht(en)", valid))
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		active, aerr := systemctlState("is-active", "wsittc-agent-scheduler.timer")
		enabled, eerr := systemctlState("is-enabled", "wsittc-agent-scheduler.timer")
		if aerr == nil && active == "active" && eerr == nil && enabled == "enabled" {
			doctorLine("Scheduler", "OK", "aktiv und aktiviert")
		} else if os.Geteuid() == 0 && filepath.Clean(configPath) == "/etc/wsittc-agent/config.toml" {
			doctorLine("Scheduler", "FAIL", fmt.Sprintf("active=%q enabled=%q", active, enabled))
			failures++
		} else {
			doctorLine("Scheduler", "INFO", "nicht als Systeminstallation geprüft")
		}
	}
	if matches, _ := filepath.Glob("/sys/class/hwmon/hwmon*/temp*_input"); len(matches) > 0 {
		doctorLine("hwmon-Sensoren", "OK", fmt.Sprintf("%d Temperaturkanäle", len(matches)))
	} else {
		doctorLine("hwmon-Sensoren", "INFO", "keine Temperaturkanäle gefunden")
	}
	fmt.Printf("\nErgebnis: %d Fehler | %d Hinweis(e)\n", failures, warnings)
	return failures
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func pct(a, b uint64) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) * 100 / float64(b)
}
func formatDuration(sec uint64) string {
	d := sec / 86400
	h := (sec % 86400) / 3600
	m := (sec % 3600) / 60
	return fmt.Sprintf("%d Tage %02d:%02d h", d, h, m)
}
func humanBytes(v uint64) string {
	const u = 1024.0
	f := float64(v)
	if f >= u*u*u*u {
		return fmt.Sprintf("%.2f TiB", f/(u*u*u*u))
	}
	if f >= u*u*u {
		return fmt.Sprintf("%.2f GiB", f/(u*u*u))
	}
	if f >= u*u {
		return fmt.Sprintf("%.2f MiB", f/(u*u))
	}
	if f >= u {
		return fmt.Sprintf("%.2f KiB", f/u)
	}
	return fmt.Sprintf("%d B", v)
}
func humanPowerOnHours(hours uint64) string {
	days := hours / 24
	remHours := hours % 24
	if hours < 24 {
		return fmt.Sprintf("ca. %d Stunden", hours)
	}
	if days < 365 {
		return fmt.Sprintf("ca. %d Tage %d Stunden", days, remHours)
	}
	years := float64(hours) / (24 * 365.25)
	return fmt.Sprintf("ca. %d Tage (≈ %.2f Jahre Dauerbetrieb)", days, years)
}

func fmtNVMeUnitsPtr(v *uint64) string {
	if v == nil {
		return "nicht verfügbar"
	}
	return humanNVMeDataUnits(*v)
}

func ptrStr(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}
func numberUint64(n json.Number) uint64 { v, _ := strconv.ParseUint(n.String(), 10, 64); return v }
func numberAt(m map[string]any, k string) (uint64, bool) {
	v, ok := m[k]
	if !ok {
		return 0, false
	}
	switch x := v.(type) {
	case float64:
		if x < 0 {
			return 0, false
		}
		return uint64(x), true
	case json.Number:
		y, e := strconv.ParseUint(x.String(), 10, 64)
		return y, e == nil
	case string:
		y, e := strconv.ParseUint(x, 10, 64)
		return y, e == nil
	}
	return 0, false
}
func floatAt(m map[string]any, k string) (float64, bool) {
	v, ok := m[k]
	if !ok {
		return 0, false
	}
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		y, e := strconv.ParseFloat(x.String(), 64)
		return y, e == nil
	case string:
		y, e := strconv.ParseFloat(x, 64)
		return y, e == nil
	}
	return 0, false
}
func nestedUint(m map[string]any, a, b string) (uint64, bool) {
	x, ok := m[a].(map[string]any)
	if !ok {
		return 0, false
	}
	return numberAt(x, b)
}
func nestedFloat(m map[string]any, a, b string) (float64, bool) {
	x, ok := m[a].(map[string]any)
	if !ok {
		return 0, false
	}
	return floatAt(x, b)
}
func nestedBool(m map[string]any, a, b string) (bool, bool) {
	x, ok := m[a].(map[string]any)
	if !ok {
		return false, false
	}
	v, ok := x[b].(bool)
	return v, ok
}
func fmtUintPtr(v *uint64) string {
	if v == nil {
		return "nicht verfügbar"
	}
	return fmt.Sprintf("%d", *v)
}
func fmtFloatPtr(v *float64, f string) string {
	if v == nil {
		return "nicht verfügbar"
	}
	return fmt.Sprintf(f, *v)
}
func commandOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s: Zeitlimit von %s überschritten", filepath.Base(name), timeout)
	}
	return out, err
}

func commandCombinedOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%s: Zeitlimit von %s überschritten", filepath.Base(name), timeout)
	}
	return out, err
}

func simplifyCmdErr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
