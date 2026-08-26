# WS.ITTC | IT-Heath-Monitor for Linux – MVP 1.0.13

Lokaler Mess-Agent für den WS.ITTC IT Health Monitor unter Linux. Version **1.0.13** ergänzt den stabilen Agenten um den zentralen WS.ITTC Policy Client. Bestehende Messungen, Wartungsmodus, Historie, Outbox und Transport bleiben kompatibel.

## Neu in 1.0.13 – Central Policy Client

Die lokale `/etc/wsittc-agent/config.toml` bleibt Bootstrap-, Transport- und Fallbackkonfiguration. Eine per Device Token empfangene Managed Policy wird getrennt unter `/var/lib/wsittc-agent/policy/` gespeichert. Daraus entsteht bei jedem Scheduler-Lauf ohne Neustart die Effective Configuration:

```text
lokale config.toml + gültige Managed Policy = Effective Configuration
```

Endpoint, Token-Datei, Credentials, TLS-Regeln, Timeout und Batch-Größe bleiben immer lokal. Policy v1.0 steuert in dieser Version `mini_health.interval_seconds` als vorhandenes Systemintervall, `disk_smart.interval_seconds` als vorhandenes Datenträgerintervall sowie die Defaultintervalle und Standarddauer des Wartungsmodus. Die bestehende `system_measurement`-Payload bleibt unverändert.

Heartbeat, Detailed Health, Inventory Policy, Immediate Events, Diagnostic Mode, Metrikauswahl und Jitter werden erkannt, validiert und gespeichert, sind in v1.0.13 aber noch nicht als neue Telemetriepfade runtime-aktiv. Die deterministische Jitter-Infrastruktur ist vorbereitet.

Bei Nichterreichbarkeit des Servers verwendet der Scheduler die letzte gültige Managed Policy weiter. Wurde noch nie eine Policy erfolgreich aktiviert, bleibt die lokale `config.toml` aktiv. Legacy Tokens erhalten keine Policy-Header; Telemetrie und Outbox funktionieren dann unverändert ohne Policy Control. Zentraler Policy Control erfordert ein individuelles Device Token.

Status anzeigen:

```bash
sudo wsittc-agent --policy-status
sudo wsittc-agent --schedule-status
sudo wsittc-agent --doctor
```

### Rollback auf v1.0.12.1

Vor dem Upgrade die installierte v1.0.12.1-Binärdatei sichern. Für den Rollback ausschließlich diese Binärdatei wieder nach `/usr/local/bin/wsittc-agent` installieren und den vorhandenen Scheduler-Timer unverändert weiterverwenden. Nicht löschen oder überschreiben: `/etc/wsittc-agent/config.toml`, die konfigurierte Token-Datei, `/var/lib/wsittc-agent/device_id`, `history/`, `outbox/` und `maintenance.json`. Die ältere Version ignoriert das zusätzliche Verzeichnis `/var/lib/wsittc-agent/policy/`; es kann für einen späteren erneuten Upgrade-Versuch erhalten bleiben.

Der Linux-Agent sammelt Rohwerte und technische Messzustände. Er entscheidet **nicht**, ob ein Gerät grün, orange oder rot ist und erzeugt keine Handlungsempfehlungen. Die fachliche Bewertung wird später zentral in **WS.ITTC** durchgeführt.

## Architekturregel ab 1.0.5

### Linux-Agent

- Hardware erkennen
- Messwerte erfassen
- vom Gerät selbst gemeldete Zustände unverändert übernehmen, z. B. `smart_passed`
- technische Messfehler und fehlende Abhängigkeiten melden
- lokale Historie führen
- JSON für die spätere WS.ITTC-Übertragung bereitstellen

### WS.ITTC

- Grenzwerte anwenden
- Hersteller- und Modellprofile berücksichtigen
- Zeitreihen bewerten
- Gesamtstatus/Ampel bilden
- Probleme erklären
- Handlungsempfehlungen erzeugen



## Korrektur in 1.0.12.1 – eindeutige Rohwert-Semantik

- Compact-Messungen lassen bewusst nicht erhobene Detailfelder vollständig weg, statt sie mit `0` zu füllen.
- Detailed-Messungen erhalten echte Nullwerte ausdrücklich als `0`.
- Betroffen sind insbesondere Netzwerkpakete, detaillierte Disk-I/O-Zähler, RAM-Detailwerte und `free_bytes` der Dateisysteme.
- Die 24h-Auswertung rechnet fehlende Compact-Detailzähler nicht als Nullwerte ein.
- JSON-Schema bleibt `1.0`.

## Neu in 1.0.12 – MVP-Stabilisierung

### Konfiguration prüfen

```bash
sudo wsittc-agent --check-config
```

Der Befehl prüft die installierte `config.toml` ohne eine Messung oder Übertragung auszulösen.

### Betriebsprüfung

```bash
sudo wsittc-agent --doctor
```

Die Betriebsprüfung kontrolliert benötigte Werkzeuge, Konfiguration, Schreibrechte für History/Outbox/Status, Outbox-Inhalt, Scheduler und – falls aktiviert – den Transport. `0 Fehler` ist das Ziel für die MVP-Abnahme.

### Outbox-Quarantäne

Eine beschädigte JSON-Datei darf die Synchronisierung späterer gültiger Nachrichten nicht blockieren. Ungültige Dateien werden deshalb nach `/var/lib/wsittc-agent/outbox/failed` verschoben und bleiben dort zur technischen Analyse erhalten. `--outbox-status` weist auf vorhandene Quarantäne-Dateien hin.

### Installationshärtung

Der Installer prüft vor dem Kopieren die SHA256-Prüfsummen, validiert die Konfiguration und bestätigt nach dem systemd-Setup, dass der Scheduler aktiv und aktiviert ist. MVP-Zielplattformen sind Debian, Ubuntu und Linux Mint.

Die reproduzierbare Abnahme ist in `MVP_TEST.md` dokumentiert.

## Neu in 1.0.11 – Historie, Pufferung und Übertragung

### Lokale Outbox

Fällige WS.ITTC-Nachrichten werden atomar unter `/var/lib/wsittc-agent/outbox` gespeichert. Das gilt unabhängig davon, ob die zentrale Übertragung bereits aktiviert ist. Dadurch bleibt der Agent offline-fähig.

```bash
sudo wsittc-agent --outbox-status
```

zeigt Anzahl und Größe der noch nicht bestätigten Nachrichten.

### Übertragung

Die Übertragung ist standardmäßig deaktiviert. Sobald die zentrale WS.ITTC-Ingest-URL und das individuelle Agent-Token vorhanden sind, kann sie in `/etc/wsittc-agent/config.toml` aktiviert werden:

```toml
[transport]
enabled = true
endpoint = "https://wsittc.example/api/v1/agent/messages"
token_file = "/etc/wsittc-agent/agent.token"
timeout = "15s"
batch_size = 20
```

Das Token liegt separat mit Dateirechten `0600` und wird niemals in die Outbox geschrieben. Externe Endpunkte müssen HTTPS verwenden.

Manueller Synchronisationstest:

```bash
sudo wsittc-agent --sync-now
```

Nur HTTP-Antworten im Bereich `2xx` bestätigen eine Nachricht. Bei Fehlern bleibt sie unverändert in der Outbox.

### Historie

Die Messhistorie wird ab 1.0.11 append-only in Tagesdateien geschrieben:

```text
fast-2026-08-22.jsonl
health-2026-08-22.jsonl
```

Dadurch entfällt das bisherige komplette Neuschreiben der History-Datei bei jeder Messung. Vorhandene `fast.jsonl` und `health.jsonl` bleiben lesbar und fließen weiterhin in die 24h-Auswertung ein.

## Überarbeitung 1.0.10.2

- systemd-Scheduler-Timer auf einen kalenderbasierten Minutentakt (`OnCalendar=*-*-* *:*:00`) umgestellt.
- korrigiert einen Praxistestfehler, bei dem der Timer als `active (elapsed)` mit `Trigger: n/a` stehen bleiben konnte und damit keine weiteren Scheduler-Läufe geplant waren.
- Installer stoppt/deaktiviert einen bereits vorhandenen Scheduler-Timer vor dem Ersetzen der Unit-Dateien und aktiviert ihn anschließend sauber neu.
- erwarteter Timerzustand nach Installation: `active (waiting)` mit einem konkreten `Trigger` für die nächste Minute.
- Wartungsende wird dadurch wieder selbstständig durch den Scheduler erkannt und ins Journal geschrieben; ein manueller Statusabruf ist dafür nicht mehr erforderlich.

## Überarbeitung 1.0.10.1

- Wartungsaktivierung wird zusätzlich mit `SYSLOG_IDENTIFIER=wsittc-agent` ins systemd-Journal geschrieben.
- automatisches Wartungsende bleibt über den Scheduler im Journal nachvollziehbar.
- manuelles Wartungsende wird ebenfalls als Agent-Ereignis protokolliert.
- bekannte Wartungsereignisse erhalten `event_type`: `maintenance_started`, `maintenance_ended` oder `maintenance_ended_manual`.
- im detaillierten Wartungsmodus ist `diagnostics.journal_events` immer vorhanden; wurden keine relevanten Ereignisse gefunden, wird `[]` statt `null` ausgegeben.
- der Normalbetrieb bleibt ohne Journal-Abfrage und ohne `diagnostics`-Block.

## Änderungen in 1.0.10

### Wartungsdiagnose und Systemereignisse

Systemereignisse werden **ausschließlich im Wartungsmodus** (`mode: maintenance`, `detail_level: detailed`) eingelesen. Der Normalbetrieb führt keine `journalctl`-Abfrage aus und bleibt dadurch schlank.

Gefiltert erfasst werden:

- eigene Meldungen des `wsittc-agent-scheduler.service`; systemd-Start-/Stop-Routinezeilen werden ausgefiltert
- Kernel-Ereignisse mit Priorität `warning` bis `emerg`
- Warnungen und Fehler des systemd-Managers (PID 1) mit Priorität `warning` bis `emerg`

Nicht ungefiltert eingelesen werden Benutzer-, Anwendungs-, Authentifizierungs-, SSH- oder sonstige Volljournal-Daten.

Jedes Ereignis wird strukturiert gespeichert mit:

- stabiler Ereignis-ID innerhalb des Bootvorgangs
- Zeitstempel
- Quelle (`wsittc_agent`, `kernel` oder `systemd`)
- systemd-Unit, soweit vorhanden
- Priorität numerisch und als Name
- Identifier / Transport, soweit vorhanden
- Ereignismeldung
- Kennzeichnung, falls eine Meldung aus Größenlimitgründen gekürzt wurde

Die Ereignisse erscheinen bei einer detaillierten Systemnachricht unter `diagnostics.journal_events`. Wartungsstart und Wartungsende werden dabei ausdrücklich als technische Agent-Ereignisse protokolliert. Gibt es im abgefragten Zeitraum keine relevanten Ereignisse, wird `journal_events: []` ausgegeben. Sie sind Rohdaten; eine fachliche Interpretation erfolgt später in WS.ITTC.

Standardkonfiguration:

```toml
[diagnostics]
journal_lookback = "15m"
journal_max_events = 100
```

Grenzen:

- `journal_lookback`: 1 Minute bis 24 Stunden
- `journal_max_events`: 1 bis 1000
- einzelne Journal-Meldungen werden auf maximal 2048 Zeichen begrenzt

Die Scheduler-Historie speichert diese Ereignisse nur bei detaillierten Wartungsmessungen. Im Normalbetrieb werden eventuell vorhandene Diagnosedaten explizit entfernt.

## Änderungen in 1.0.9

### WS.ITTC JSON-Schema 1.0

Jede WS.ITTC-Nachricht enthält `schema_version`, `message_type`, `message_id`, `collected_at`, `mode`, `detail_level`, `agent` und `device`.

Unterstützte Nachrichtentypen:

- `inventory` – statische/selten veränderte Hardwaredaten
- `system_measurement` – Systemmessung im aktiven Betriebsmodus
- `disk_measurement` – SMART-/Datenträgermessung im aktiven Betriebsmodus
- `full_snapshot` – manueller vollständiger Diagnose-Snapshot

CLI für Tests:

```bash
wsittc-agent --json-system
wsittc-agent --json-disk
wsittc-agent --json-inventory
wsittc-agent --json
```

### Normalbetrieb = kompakt

- `mode: normal`
- `detail_level: compact`
- System standardmäßig alle 5 Minuten
- Datenträger standardmäßig alle 120 Minuten
- überträgt die für das zentrale Monitoring benötigten Kern-Rohwerte
- keine vollständigen CPU-Sensorlisten, RAM-Cache-/Buffer-Details, Paket-/Queue-Details oder komplette ATA-SMART-Tabelle

### Wartungsmodus = detailliert

- `mode: maintenance`
- `detail_level: detailed`
- System standardmäßig jede Minute
- Datenträger standardmäßig alle 10 Minuten
- zusätzliche CPU-Sensoren, RAM-Details, Netzwerk-/I/O-Details, NVMe-Zähler und vollständige ATA-SMART-Attribute
- nach Ablauf automatischer Rückfall in den Normalbetrieb

### Stabile Identitäten

- Gerät bevorzugt DMI Product UUID, danach Machine-ID.
- Datenträger verwenden primär Seriennummer + Modell; WWN dient als zusätzlicher Identifikator und Fallback. Wechselnde Linux-Gerätenamen sind nicht die primäre Identität.
- Netzwerkinterfaces verwenden primär die MAC-Adresse.
- Dateisysteme verwenden primär die UUID.
- CPU-, RAM- und GPU-Inventarobjekte erhalten ebenfalls eine dokumentierte `id_source`.
- dynamische Mountpoints wurden aus dem statischen Datenträgerinventar entfernt.

### Kompatibilität

- `--identity` zeigt die stabilen WS.ITTC-IDs kompakt.
- `--legacy-json` bleibt für Vergleichs-/Migrationstests verfügbar.
- keine API-Übertragung, Ampelbewertung oder Handlungsempfehlung in v1.0.10.

## Änderungen in 1.0.8

### Konfigurierbare Messintervalle

Die Standardkonfiguration liegt nach Installation unter:

```text
/etc/wsittc-agent/config.toml
```

Standardwerte:

```toml
[intervals]
system = "5m"
disk = "120m"

[maintenance]
system = "1m"
disk = "10m"
default_duration = "2h"

[diagnostics]
journal_lookback = "15m"
journal_max_events = 100
```

- Systemmessungen: standardmäßig alle 5 Minuten
- Datenträger-/SMART-/NVMe-Messungen: standardmäßig alle 120 Minuten
- Mindestintervall System: 1 Minute
- Mindestintervall Datenträger: 5 Minuten
- Änderungen an der Konfiguration benötigen keine Neuinstallation und keinen `daemon-reload`.
- Eine vorhandene `/etc/wsittc-agent/config.toml` wird bei Updates nicht überschrieben. Fehlt darin die Transporttabelle vollständig, ergänzt der Installer genau eine deaktivierte `[transport]`-Tabelle. Bereits vorhandene Transportwerte (Endpoint, Token-Datei, Timeout und Batch-Größe) bleiben unverändert.

### Temporärer Wartungsmodus

Für Wartung und Diagnose können engere Intervalle zeitlich begrenzt aktiviert werden:

```bash
sudo wsittc-agent --maintenance 2h
```

Alternativ die in der Konfiguration definierte Standarddauer:

```bash
sudo wsittc-agent --maintenance default
```

Vorzeitig beenden:

```bash
sudo wsittc-agent --maintenance-off
```

Aktiven Zeitplan anzeigen:

```bash
sudo wsittc-agent --schedule-status
```

Nach Ablauf der Wartungsdauer fällt der Agent automatisch auf die normalen Intervalle zurück. Beim nächsten Scheduler-Lauf wird dieser Übergang einmalig protokolliert, einschließlich der wieder aktiven Normalintervalle.

### Scheduler statt fester Mess-Timer

Ab 1.0.8 gibt es nur noch einen systemd-Scheduler, der einmal pro Minute prüft, ob eine System- oder Datenträgermessung fällig ist. Dadurch lassen sich Intervalle über die Konfigurationsdatei ändern, ohne systemd-Timer neu zu schreiben.

Wichtig: Die spätere WS.ITTC-API ist noch nicht Bestandteil von 1.0.10. Die hier definierten Intervalle steuern aktuell die lokale Mess-/Historienfrequenz und bilden die Grundlage für die spätere Übertragungsfrequenz.

## Änderungen in 1.0.7

### System-Rohdaten vervollständigt

- aktuelle durchschnittliche CPU-Frequenz aus Linux `cpufreq`, soweit verfügbar
- RAM `MemFree`, Cache, Buffer und verfügbarer Speicher getrennt
- Swap frei zusätzlich zum belegten und gesamten Swap

### Dateisysteme Linux-konform

- `free_bytes` basiert auf `f_bfree` und enthält auch reservierte Blöcke
- `available_bytes` basiert auf `f_bavail` und beschreibt den für normale Benutzer verfügbaren Platz
- `used_bytes` basiert auf `total - free`
- `used_percent` wird wie bei üblichen Linux-Werkzeugen aus `used / (used + available)` berechnet

### Disk-I/O erweitert

Pro physischem Kernel-Blockgerät werden kumulative Rohzähler erfasst:

- Reads / Writes
- gelesene / geschriebene Bytes
- Read Time / Write Time
- aktuell laufende I/Os
- I/O Time
- Weighted I/O Time

### Netzwerk erweitert

Pro Netzwerkinterface außer Loopback werden soweit verfügbar erfasst:

- MAC-Adresse
- Link-/Betriebsstatus
- Carrier
- Linkgeschwindigkeit
- MTU
- RX/TX Bytes
- RX/TX Pakete
- RX/TX Errors
- RX/TX Drops

Disk-I/O und Netzwerk sind jetzt auch Bestandteil des vollständigen `--json`-Snapshots und nicht nur der 1-Minuten-Historie. Die 24h-Rohhistorie berücksichtigt die zusätzlichen Paket- und I/O-Zähler.

## Änderungen in 1.0.6

### Datenträger-Inventar erweitert

- Firmware-Version aus `smartctl` wird erfasst, soweit verfügbar.
- WWN wird aus den von `smartctl` gelieferten Rohdaten gebildet, soweit verfügbar.
- SMART-enabled wird als technischer Gerätezustand gespeichert, soweit gemeldet.

### NVMe-Rohdaten erweitert

Zusätzlich werden erfasst, soweit das Laufwerk und `smartctl` die Werte bereitstellen:

- `Available Spare Threshold`
- Host Read Commands
- Host Write Commands
- Controller Busy Time
- zusätzliche NVMe-Temperatursensoren

Die Werte werden nicht lokal bewertet.

### ATA/SATA SMART herstellerneutral

Für ATA-HDDs und SATA-SSDs wird die vollständige von `smartctl -j` gelieferte SMART-Attributtabelle strukturiert gespeichert. Pro Attribut werden – soweit vorhanden – übernommen:

- ID
- Name
- aktueller normalisierter Wert
- schlechtester normalisierter Wert
- Schwellenwert
- `when_failed`
- Flags
- numerischer Rohwert
- Rohwert-Text

Damit muss der Agent keine herstellerspezifische SSD-Lebensdauerlogik enthalten. Die spätere Interpretation erfolgt zentral in WS.ITTC.

Zusätzlich werden häufig benötigte ATA-Fehlerzähler als eigene Rohfelder herausgezogen:

- Reallocated Sectors (ID 5)
- Reported Uncorrectable (ID 187)
- Command Timeout (ID 188)
- Reallocation Event Count (ID 196)
- Current Pending Sectors (ID 197)
- Offline Uncorrectable (ID 198)
- UDMA CRC Error Count (ID 199)

Mit `--technical` wird die erfasste ATA-SMART-Tabelle zusätzlich menschenlesbar ausgegeben.

## Änderungen in 1.0.5

### Lokale Bewertung entfernt

Aus den Messdaten wurden die lokalen Bewertungsfelder entfernt:

- `overall_status`
- `status`
- `reasons`
- Grün/Orange/Rot-Grenzwerte für CPU, RAM, Dateisysteme und Datenträger
- lokale 24h-Trendbewertung

Der Agent gibt nur noch Messwerte aus. `SMART PASSED/FAILED` bleibt erhalten, weil dies ein vom Laufwerk bzw. `smartctl` gelieferter Rohzustand ist.

### CPU-Temperaturerkennung verbessert

1.0.4 verwendete vereinfacht den höchsten passenden `hwmon`-Temperaturwert. Das konnte einen fremden Sensor fälschlich als CPU-Temperatur zuordnen.

1.0.5 akzeptiert für den CPU-Wert nur bekannte CPU-Sensorquellen, unter anderem:

- `coretemp`
- `k10temp`
- `zenpower`
- `x86_pkg_temp`
- `cpu_thermal`
- `soc_thermal`

Bekannte NVMe-, Laufwerks-, GPU- und ACPI-Sensoren werden nicht als CPU-Temperatur verwendet.

Zusätzlich werden Quelle und Label gespeichert, z. B.:

```json
{
  "temperature_c": 73.0,
  "temperature_source": "coretemp",
  "temperature_label": "Package id 0",
  "temperature_sensors": [
    {
      "type": "cpu_package",
      "source": "coretemp",
      "label": "Package id 0",
      "temperature_c": 73.0
    }
  ]
}
```

Mit `--technical` werden erkannte CPU-Sensoren auch in der Textausgabe einzeln angezeigt.

### Externe Befehle mit Zeitlimit

Externe Hardwarewerkzeuge laufen jetzt mit Zeitlimit, damit eine hängende Abfrage den Agenten nicht unbegrenzt blockiert:

- `uname`: 3 s
- `lscpu`: 5 s
- `lspci`: 5 s
- `lsblk`: 5 s
- `dmidecode`: 8 s
- `smartctl`: 20 s

## Erfasste Rohwerte

### System

- Distribution, Version, Kernel, Architektur, Hostname
- Uptime
- CPU-Auslastung
- Load Average 1/5/15 Minuten
- logische CPUs
- aktuelle durchschnittliche CPU-Frequenz, soweit `cpufreq` verfügbar ist
- eindeutig zuordenbare CPU-Temperatursensoren
- RAM gesamt, verfügbar, frei, belegt, Cache, Buffer und Prozent
- Swap gesamt, frei, belegt und Prozent

### Hardware-Inventar

- Systemhersteller und Gerätemodell
- Mainboard-Hersteller und Modell
- BIOS-Hersteller, Version und Datum
- CPU-Modell, Hersteller, Architektur, Sockel, Kerne/Threads, maximale Frequenz, Virtualisierung
- RAM-Module über `dmidecode`, soweit verfügbar
- GPU-/Display-Controller und Kernel-Treiber über `lspci`, soweit verfügbar

### Dateisysteme

Je relevantem gemounteten Dateisystem:

- Gerät
- Mountpoint
- Dateisystemtyp
- Gesamtgröße
- belegt
- frei inklusive reservierter Blöcke
- für normale Benutzer verfügbar
- Prozent belegt nach Linux/`df`-Logik


### Disk-I/O

Je physischem Kernel-Blockgerät:

- Reads / Writes
- gelesene / geschriebene Bytes
- Lese-/Schreibzeit
- aktuell laufende I/Os
- I/O-Zeit
- gewichtete I/O-Zeit

### Netzwerk

Je Interface außer Loopback, soweit vom Kernel bereitgestellt:

- Interface, MAC, Status, Carrier, Geschwindigkeit, MTU
- RX/TX Bytes und Pakete
- RX/TX Errors und Drops

### Physische Datenträger

- HDD, SATA-SSD und NVMe
- Pfad, Modell, Hersteller, Seriennummer
- Transporttyp
- Kapazität
- Mountpoints
- SMART verfügbar
- SMART PASSED/FAILED als Rohwert
- smartctl Exitstatus und technische Hinweise
- Temperatur
- Power-on Hours
- Power Cycles
- Percentage Used, soweit vorhanden
- Available Spare, soweit vorhanden
- Unsafe Shutdowns
- Media Errors
- Critical Warning
- Error Log Entries
- Warning/Critical Temperature Time
- Reallocated Sectors
- Pending Sectors
- Offline Uncorrectable
- NVMe Data Units Read/Written

Nicht gemountete physische Laufwerke bleiben sichtbar. Speicherbelegung wird dann nicht erfunden.

## 24-Stunden-Aufzeichnung und Scheduler

Die manuelle Kompatibilität bleibt erhalten:

```bash
sudo wsittc-agent --record-fast
sudo wsittc-agent --record-health
```

Im installierten Normalbetrieb übernimmt jedoch der Scheduler die Fälligkeit anhand von `/etc/wsittc-agent/config.toml`.

Scheduler einmal manuell ausführen:

```bash
sudo wsittc-agent --run-scheduled
```

Aktive Intervalle prüfen:

```bash
sudo wsittc-agent --schedule-status
```

Rohwerte der letzten 24 Stunden:

```bash
sudo wsittc-agent --history-24h
```

Die Ausgabe zeigt ausschließlich Messstatistiken und Zählerdifferenzen. Es findet keine lokale fachliche Bewertung statt.

## Direkt testen

AMD64/x86-64:

```bash
chmod +x dist/wsittc-agent-linux-amd64
sudo ./dist/wsittc-agent-linux-amd64
```

ARM64:

```bash
chmod +x dist/wsittc-agent-linux-arm64
sudo ./dist/wsittc-agent-linux-arm64
```

WS.ITTC Schema-1.0-JSON:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --json
```

Stabile Geräte-/Hardware-IDs kompakt anzeigen:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --identity
```

Altes v1.0.8-JSON für Migrationstests:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --legacy-json
```

Technische Details inklusive einzelner CPU-Temperatursensoren:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --technical
```

Detaillierte Systemmessung inklusive gefilterter Journal-Ereignisse testen:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --maintenance 5m --config ./config.toml
sudo ./dist/wsittc-agent-linux-amd64 --json-system --config ./config.toml
```

Unter `diagnostics.journal_events` erscheinen nur dann Ereignisse, wenn im konfigurierten Zeitraum passende gefilterte Journal-Einträge vorhanden sind.

Voraussetzungen prüfen:

```bash
sudo ./dist/wsittc-agent-linux-amd64 --doctor
```

## Installation

```bash
sudo ./install.sh
```

Installationsziele:

```text
/usr/local/bin/wsittc-agent
/etc/wsittc-agent/config.toml
/var/lib/wsittc-agent/history/
```

Der Scheduler prüft einmal pro Minute nur die Fälligkeit der konfigurierten Messungen.

Timer prüfen:

```bash
systemctl status wsittc-agent-scheduler.timer
```

Konfiguration bearbeiten:

```bash
sudo nano /etc/wsittc-agent/config.toml
```

Die geänderten Werte werden automatisch beim nächsten Scheduler-Lauf berücksichtigt.

## Abhängigkeiten

Für vollständige Datenträgerwerte:

```bash
sudo apt install smartmontools
```

Für GPU- und RAM-Inventar:

```bash
sudo apt install pciutils dmidecode
```

## Noch nicht Bestandteil von 1.0.10

- WS.ITTC API-Anbindung
- zentrales Regelwerk/Ampel
- Handlungsempfehlungen
- hersteller-/modellspezifische Grenzwerte
- zentrale hersteller-/modellspezifische SATA-SSD-Auswertung in WS.ITTC
- Netzwerk- und I/O-Bewertung in WS.ITTC
- kontinuierliche service-spezifische Zustandsüberwachung (über die in 1.0.10 ergänzten gefilterten Systemereignisse hinaus)
- Update-/Security-Analyse
- Proxmox/VM-/Container-spezifische Module
- Backupstatus

## Deinstallation

```bash
sudo ./uninstall.sh
```

Historiedaten werden dabei absichtlich nicht automatisch gelöscht.
