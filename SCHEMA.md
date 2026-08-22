# WS.ITTC Agent-Datenmodell – Schema 1.0

Dieses Dokument beschreibt das seit WS.ITTC Linux Agent v1.0.9 verwendete versionierte JSON-Datenmodell. v1.0.11 ändert das Schema nicht, sondern ergänzt die verlustsichere lokale Pufferung und den HTTP-Transport der bestehenden Schema-1.0-Nachrichten.

## Grundregel

Der Linux-Agent liefert Mess- und Inventardaten. Fachliche Bewertung, Ampelstatus und Handlungsempfehlungen sind nicht Bestandteil des Agent-Schemas.

## Betriebsarten

Schema 1.0 unterscheidet ausdrücklich zwischen Normalbetrieb und Wartungsmodus.

### Normalbetrieb

- `mode: normal`
- `detail_level: compact`
- Systemmessung standardmäßig alle 5 Minuten
- Datenträger-/SMART-Messung standardmäßig alle 120 Minuten
- nur Rohwerte, die für das laufende zentrale Monitoring benötigt werden

### Wartungsmodus

- `mode: maintenance`
- `detail_level: detailed`
- Systemmessung standardmäßig alle 1 Minute
- Datenträger-/SMART-Messung standardmäßig alle 10 Minuten
- zusätzliche technische Diagnose-Rohdaten
- gefilterte Journal-/Systemereignisse unter `diagnostics.journal_events`, soweit vorhanden
- zeitlich begrenzt; danach automatischer Rückfall auf Normalbetrieb

## Envelope

```json
{
  "schema_version": "1.0",
  "message_type": "system_measurement",
  "message_id": "msg_...",
  "collected_at": "2026-08-22T09:30:00+02:00",
  "mode": "normal",
  "detail_level": "compact",
  "agent": {},
  "device": {},
  "measurements": {}
}
```

## Nachrichtentypen

### `inventory`

Selten veränderte Hardwaredaten:

- System/Mainboard/BIOS
- CPU-Hardware
- RAM-Module
- GPU
- physische Datenträger
- Netzwerkinterfaces

Dynamische Mountpoints werden nicht als statische Datenträgereigenschaft gespeichert.

### `system_measurement`

Zeitabhängige Systemwerte. Im Normalbetrieb kompakt, im Wartungsmodus detailliert.

Normalbetrieb enthält unter anderem:

- Uptime
- CPU-Auslastung und Load
- CPU-Frequenz und Haupttemperatur, soweit verfügbar
- RAM-/Swap-Kernwerte
- Dateisystembelegung
- gelesene/geschriebene Bytes und I/O-Zeit
- Netzwerkstatus, RX/TX Bytes, Errors und Drops

Wartungsmodus ergänzt unter anderem:

- einzelne CPU-Temperatursensoren
- RAM Free/Cache/Buffer und Swap Free
- rohe Dateisystem-Freiblöcke
- Read/Write-Anzahl und Read/Write-Zeiten
- I/O in Progress und Weighted I/O Time
- Carrier, Linkgeschwindigkeit, MTU und Paketanzahlen
- gefilterte Agent-, Kernel- und systemd-Manager-Ereignisse, soweit vorhanden

### `disk_measurement`

SMART-/NVMe-/ATA-Rohwerte. Im Normalbetrieb werden die für die zentrale Health-Auswertung relevanten Kernwerte übertragen. Im Wartungsmodus kommen Diagnose-Rohdaten hinzu.

Normalbetrieb enthält unter anderem:

- SMART verfügbar/enabled/passed
- Temperatur
- Power-on Hours und Power Cycles
- Percentage Used / Available Spare / Spare Threshold
- Unsafe Shutdowns
- Media Errors / Critical Warning / Error Log Entries
- ATA-Fehlerzähler wie Reallocated, Pending und Offline Uncorrectable
- Speicherbelegung des Laufwerks, soweit berechenbar

Wartungsmodus ergänzt unter anderem:

- zusätzliche NVMe-Temperatursensoren
- Data Units Read/Written
- Host Read/Write Commands
- Controller Busy Time
- vollständige ATA-SMART-Attributtabelle
- smartctl Exitstatus und technische Hinweise

### `full_snapshot`

Manueller vollständiger Diagnose-Snapshot. Er enthält Inventar sowie System- und Datenträgermessungen in detaillierter Form. Er ist nicht für die regelmäßige 5-Minuten-Übertragung vorgesehen.

## CLI für Schema-Tests

```bash
wsittc-agent --json-system
wsittc-agent --json-disk
wsittc-agent --json-inventory
wsittc-agent --json
```

`--json-system` und `--json-disk` berücksichtigen automatisch den aktuell aktiven Normal- oder Wartungsmodus.

## Identitäten

IDs enthalten keine DMI-UUID, Machine-ID, Seriennummer oder MAC im Klartext. Diese Quellen werden vor Verwendung mit SHA-256 gehasht und gekürzt.

### Gerät

Priorität:

1. DMI Product UUID → `id_source: dmi_product_uuid`
2. `/etc/machine-id` → `id_source: machine_id`
3. Hardware-/Hostname-Fallback → `id_source: hardware_fallback`

### Datenträger

Priorität:

1. Seriennummer + Modell → `id_source: serial`
2. WWN → `id_source: wwn` (Fallback, falls keine nutzbare Seriennummer vorhanden ist)
3. Modell + Kapazität + Kernelpfad → Fallback
4. Kernelpfad → letzter Fallback

Linux-Gerätenamen wie `/dev/nvme0n1` sind keine primäre Identität.

### Netzwerkinterfaces

Primär wird die MAC-Adresse verwendet. Der Interface-Name ist nur Fallback.

### Dateisysteme

Primär wird `/dev/disk/by-uuid` verwendet. Ist keine UUID verfügbar, wird ein Mountpoint-Fallback genutzt.

### Weitere Inventar-IDs

- CPU: `id_source: cpu_signature`
- RAM-Modul: `id_source: dmi_locator`
- GPU: `id_source: pci_address`

## diagnostics

Enthält ausschließlich technische Diagnose-Rohdaten und Hinweise zur Messung. Es enthält keine fachliche Gesundheitsbewertung.

### `journal_events` (ab Agent v1.0.10; Wartungsereignisse ab v1.0.10.1)

Das Feld wird nur bei `system_measurement` im Wartungsmodus (`detail_level: detailed`) erzeugt. Im Normalbetrieb wird das Journal nicht abgefragt. Im Wartungsmodus ist das Feld immer vorhanden; wenn keine passenden Ereignisse gefunden wurden, lautet der Wert `[]`.

Gefilterte Quellen:

- Ausgaben des WS.ITTC-Scheduler-Agentprozesses; systemd-Routinezeilen zum Start/Ende des Oneshoot-Services werden nicht übernommen
- Kernel-Ereignisse Priorität `warning` bis `emerg`
- systemd-Manager (PID 1) Priorität `warning` bis `emerg`

Beispiel:

```json
{
  "diagnostics": {
    "journal_events": [
      {
        "id": "event_...",
        "timestamp": "2026-08-22T10:43:17+02:00",
        "source": "wsittc_agent",
        "event_type": "maintenance_ended",
        "unit": "wsittc-agent-scheduler.service",
        "priority": 6,
        "priority_name": "info",
        "identifier": "wsittc-agent",
        "transport": "stdout",
        "message": "Wartungsmodus automatisch beendet; Normalbetrieb wieder aktiv | System 5m0s | Datenträger 2h0m0s"
      }
    ]
  }
}
```


Bekannte Agent-Ereignistypen:

- `maintenance_started` – Wartungsmodus aktiviert
- `maintenance_ended` – Wartungsmodus automatisch beendet
- `maintenance_ended_manual` – Wartungsmodus manuell beendet
- `agent_event` – sonstige technische Agent-Meldung

Die Aktivierung und das manuelle Ende werden vom CLI-Aufruf zusätzlich mit dem Identifier `wsittc-agent` ins systemd-Journal geschrieben. Das automatische Ende wird durch den systemd-Scheduler protokolliert.

Die Event-ID wird aus Boot-ID, Zeitstempel, Unit/Identifier und Originalmeldung abgeleitet. Einzelne Meldungen werden auf 2048 Zeichen begrenzt. Anzahl und Rückblickzeitraum sind über `diagnostics.journal_max_events` und `diagnostics.journal_lookback` konfigurierbar.

Nicht Bestandteil dieser Erfassung sind ungefilterte Benutzer-, Authentifizierungs-, SSH- oder Anwendungslogs.

## Kompatibilität

`--legacy-json` stellt für Vergleichs- und Migrationstests die vorherige unversionierte Struktur bereit.

## Noch nicht Teil von Schema 1.0 / v1.0.10

- HTTP/API-Transport
- Authentifizierung und Agent-Registrierung
- Server-seitig vergebene WS.ITTC-Asset-ID
- zentrale Bewertung/Ampel
- Handlungsempfehlungen

## Transport in Agent v1.0.11

Der Transport verändert den JSON-Inhalt nicht. Jede Nachricht wird zunächst als vollständiges Schema-1.0-JSON in der lokalen Outbox gespeichert.

Bei der HTTP-Übertragung werden zusätzlich folgende Header verwendet:

- `Content-Type: application/json`
- `Authorization: Bearer <Agent-Token>`
- `User-Agent: wsittc-linux-agent/1.0.11`
- `X-WSITTC-Schema-Version: 1.0`
- `X-WSITTC-Message-ID: msg_...`

Eine HTTP-2xx-Antwort gilt als Bestätigung. Erst danach wird die lokale Outbox-Datei gelöscht.
