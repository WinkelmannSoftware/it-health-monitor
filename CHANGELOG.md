# Changelog

## 1.0.13 – 2026-08-24 – Central Policy Client

- Paket-Bugfix `v1.0.13.2`: Installer ergänzt `[transport]` nur bei echten Legacy-Konfigurationen ohne Transporttabelle; bestehende Transportwerte bleiben unverändert und Neuinstallationen erhalten die Tabelle ausschließlich aus dem Template.
- Paketkonvention: Archiv `wsittc-linux-agent-v1.0.13.2.zip`, Projektordner im Archiv weiterhin `wsittc-linux-agent-v1.0.13` und interne Agent-Version weiterhin `1.0.13`.
- Policy-Hinweise aus erfolgreicher normaler Ingestion über `X-WSITTC-Desired-Policy-Version` und `X-WSITTC-Policy-ETag` ergänzt.
- Device-Token-Policy-Download mit ETag/`If-None-Match`, korrektem `304 Not Modified` und zentral validierter URL-Ableitung implementiert.
- Policy-Schema `1.0` wird strikt dekodiert, vollständig validiert und mit der serverkompatiblen kanonischen SHA-256-Berechnung geprüft.
- Managed Policy wird getrennt von `config.toml` atomar als `active.json` gespeichert; der vorige Stand bleibt als `previous.json` erhalten.
- Effective Configuration übernimmt ausschließlich vorhandene Monitoring-/Schedulerwerte aus einer gültigen Managed Policy; Transport und Credentials bleiben lokal.
- `applied`, `rejected` und `error` Policy Reports sowie persistente Pending Reports mit Wiederholungsversuch ergänzt.
- Bei Server- oder Policy-Fehlern bleibt die letzte gültige Policy aktiv; ohne jemals angewendete Policy gilt weiterhin die lokale Konfiguration.
- Legacy-Token-Ingestion ohne Policy-Header bleibt unverändert und löst keinen Policy-Download aus.
- Neue CLI-Ausgabe `--policy-status`; `--doctor` und `--schedule-status` zeigen Policy- und Effective-Config-Informationen.

## 1.0.12.1 – 2026-08-22

- Korrektur der Compact-Historie: bewusst nicht erhobene Detailwerte werden nicht mehr als künstliche `0` serialisiert, sondern vollständig weggelassen.
- Netzwerk `rx_packets`/`tx_packets`, detaillierte Disk-I/O-Zähler, RAM-Detailwerte und Dateisystem-`free_bytes` werden im Compact-Modus nicht gespeichert.
- Detailed-Modus bewahrt echte Nullwerte ausdrücklich, damit `0` eindeutig einen gemessenen Nullwert und nicht „nicht erhoben“ bedeutet.
- Schema-1.0-Systemnachrichten verwenden für modusspezifische Detailwerte optionale Felder; echte Nullwerte bleiben im Wartungsmodus erhalten.
- 24h-Auswertung ignoriert Detailzähler aus Compact-Messungen, statt fehlende Werte als Null in die Statistik aufzunehmen.
- Manuelle `--record-fast`-/`--record-health`-Ausgaben zeigen jetzt den tatsächlich verwendeten Tagesdateinamen statt der alten Legacy-Dateinamen.
- JSON-Schema-Version bleibt `1.0`; die Änderung präzisiert die Semantik fehlender Felder rückwärtskompatibel.
- Paketkonvention: Archiv `wsittc-linux-agent-v1.0.12.1.zip`, Projektordner im Archiv weiterhin `wsittc-linux-agent-v1.0.12`.

## 1.0.12 – 2026-08-22

- MVP-Stabilisierung und produktionsnahe Betriebsprüfung.
- Neuer Befehl `--check-config` zur expliziten Konfigurationsvalidierung.
- `--doctor` prüft Konfiguration, Verzeichnisse, Outbox, Scheduler und Transportzustand.
- Installer verifiziert SHA256-Prüfsummen vor der Installation.
- Installer erkennt MVP-Zielplattformen Debian, Ubuntu und Linux Mint bzw. apt-basierte Ableitungen.
- Installer prüft nach der Installation, dass der systemd-Timer aktiv und aktiviert ist.
- Beschädigte Outbox-Nachrichten blockieren die Synchronisierung nicht mehr, sondern werden nach `outbox/failed` verschoben.
- `MVP_TEST.md` dokumentiert einen reproduzierbaren Abnahmetest.


## 1.0.11 – 2026-08-22

- lokale WS.ITTC-Outbox unter `/var/lib/wsittc-agent/outbox` eingeführt.
- jede fällige System- und Datenträgermessung wird zuerst als Schema-1.0-Nachricht atomar lokal gepuffert.
- Inventar kann mit `--queue-inventory` separat gepuffert werden; der Installer legt beim ersten Start einen Inventardatensatz in die Outbox.
- `--outbox-status` zeigt Anzahl, Datenmenge sowie älteste/neueste gepufferte Nachricht.
- `--sync-now` überträgt gepufferte Nachrichten manuell.
- optionaler HTTP-Transport über `[transport]` in `config.toml`; standardmäßig deaktiviert, solange keine WS.ITTC-API konfiguriert ist.
- Authentifizierung über individuelles Bearer-Token aus `/etc/wsittc-agent/agent.token`; Token wird nicht in Messdaten oder Outbox-Dateien gespeichert.
- externe Endpunkte müssen HTTPS verwenden; unverschlüsseltes HTTP ist ausschließlich für localhost-Entwicklung erlaubt.
- eine Outbox-Nachricht wird erst nach einer erfolgreichen HTTP-2xx-Antwort gelöscht; Netzwerk-/Serverfehler lassen sie unverändert gepuffert.
- Scheduler-Synchronisierung ist fehlertolerant: Messung und Pufferung bleiben auch bei nicht erreichbarer WS.ITTC-Zentrale funktionsfähig.
- lokale Historie auf append-only Tagesdateien `fast-YYYY-MM-DD.jsonl` und `health-YYYY-MM-DD.jsonl` umgestellt.
- bestehende Legacy-Dateien `fast.jsonl` und `health.jsonl` bleiben für Fälligkeitsprüfung und 24h-Auswertung lesbar.
- Tageshistorien werden ohne komplettes Neuschreiben angehängt; alte Tagesdateien werden nach ausreichendem 24h-Puffer bereinigt.
- Scheduler-Service kennt jetzt explizit `--outbox-dir /var/lib/wsittc-agent/outbox`.
- Deinstallation bewahrt Historie, Outbox, Konfiguration und Agent-Token.
- JSON-Schema bleibt `1.0`; keine Ampel, Bewertung oder Handlungsempfehlung im Agenten.

## 1.0.10.2 – 2026-08-22

- Fehler aus Praxistest behoben: Scheduler-Timer konnte nach der Installation `active (elapsed)` mit `Trigger: n/a` anzeigen und dadurch nicht mehr minütlich auslösen.
- Timer von `OnBootSec`/`OnUnitActiveSec` auf `OnCalendar=*-*-* *:*:00` umgestellt.
- `AccuracySec=1s` für klaren Minutentakt gesetzt; `Persistent=true` bleibt erhalten.
- Installer stoppt und deaktiviert einen vorhandenen Scheduler-Timer vor dem Unit-Update und aktiviert ihn anschließend sauber neu.
- erwarteter Zustand: `active (waiting)` und ein konkreter nächster Trigger.
- automatisches Wartungsende wird damit ohne manuellen CLI-Aufruf erkannt und als Agent-Ereignis ins Journal geschrieben.
- keine Änderung am JSON-Schema `1.0` oder an den Messintervallen.
- Paketkonvention: Archivrevision `v1.0.10.2`, Projektordner im Archiv weiterhin `wsittc-linux-agent-v1.0.10`.

## 1.0.10.1 – 2026-08-22

- Wartungsaktivierung wird zusätzlich ins systemd-Journal geschrieben und ist dadurch im Detailmodus abrufbar.
- manuelles Wartungsende wird als eigenes Agent-Ereignis protokolliert.
- bekannte Wartungszustände erhalten strukturierte `event_type`-Werte: `maintenance_started`, `maintenance_ended`, `maintenance_ended_manual`.
- detaillierte Systemnachrichten enthalten `diagnostics.journal_events: []`, wenn die Journal-Diagnose erfolgreich lief, aber keine relevanten Ereignisse gefunden wurden; `null` wird dafür nicht mehr verwendet.
- Normalbetrieb bleibt ohne Journal-Abfrage und ohne zusätzliche Diagnose-Datenlast.
- Paketkonvention: Archivrevision `v1.0.10.1`, Projektordner im Archiv weiterhin `wsittc-linux-agent-v1.0.10`.

## 1.0.10 – 2026-08-22

- Wartungsdiagnose um gefilterte systemd-Journal-/Systemereignisse erweitert.
- Journal-Abfragen erfolgen ausschließlich im Wartungsmodus (`detail_level: detailed`); der Normalbetrieb bleibt ohne Journalzugriff.
- Erfasst werden eigene WS.ITTC-Agent-Meldungen, Kernel-Warnungen/-Fehler sowie Warnungen/Fehler des systemd-Managers (PID 1).
- minütliche systemd Start-/Stop-Routinezeilen des Scheduler-Oneshot-Services werden bewusst ausgefiltert.
- strukturierte `diagnostics.journal_events` mit Ereignis-ID, Zeitstempel, Quelle, Unit, Priorität, Identifier, Transport und Meldung ergänzt.
- Journal-Meldungen werden auf 2048 Zeichen begrenzt; Kürzungen werden mit `truncated: true` markiert.
- neue Konfigurationswerte `diagnostics.journal_lookback` (Standard 15m) und `diagnostics.journal_max_events` (Standard 100).
- gültige Grenzen: Rückblick 1m bis 24h, maximal 1 bis 1000 Ereignisse.
- detaillierte Scheduler-Systemhistorie speichert die gefilterten Ereignisse; kompakte Normalmessungen entfernen Journal-Daten explizit.
- `--json-system` liest im aktiven Wartungsmodus die gefilterten Ereignisse für Diagnose-/WS.ITTC-Schema-Tests ein.
- bestehendes WS.ITTC Schema `1.0` bleibt erhalten; die neuen Diagnosefelder sind optional und rückwärtskompatibel.
- Normalbetrieb bleibt still; sichtbare Agent-Ausgaben beschränken sich weiterhin auf Wartungsaktivierung/-ende und technische Fehler.
- keine zentrale Bewertung, Ampel oder Handlungsempfehlung im Agenten ergänzt.

## 1.0.9 – 2026-08-22

- Automatischer Ablauf des Wartungsmodus wird einmalig protokolliert; die Rückkehr in den Normalbetrieb zeigt die wieder aktiven System- und Datenträgerintervalle an.
- Korrektur: Seriennummer + Modell bleibt die kanonische Datenträger-ID; WWN ist Zusatzmerkmal/Fallback. Dadurch ändert sich die Disk-ID nicht, wenn ein späterer Agent erstmals eine WWN erkennt.
- versioniertes WS.ITTC JSON-Schema `1.0` eingeführt.
- Normalbetrieb und Wartungsmodus sind im Datenvertrag explizit über `mode` und `detail_level` getrennt.
- Normalbetrieb liefert kompakte Monitoring-Daten; Wartungsmodus liefert detaillierte Diagnose-Rohdaten.
- Nachrichtentypen `inventory`, `system_measurement`, `disk_measurement` und `full_snapshot` eingeführt.
- `--json-system`, `--json-disk` und `--json-inventory` ergänzt; sie berücksichtigen den aktiven Betriebsmodus.
- `--json` bleibt als manueller detaillierter `full_snapshot` erhalten.
- Normalbetrieb lässt u. a. einzelne CPU-Sensorlisten, RAM Cache/Buffer, detaillierte Netzwerk-/I/O-Zähler, zusätzliche NVMe-Zähler und vollständige ATA-SMART-Attribute weg.
- Wartungsmodus führt diese Diagnosefelder mit und nutzt weiterhin die engeren 1-/10-Minuten-Intervalle.
- lokale Scheduler-Historie kennzeichnet Messungen mit `mode` und `detail_level`.
- Datenträger-Messungen des Schedulers erfassen nicht mehr unnötig das vollständige Hardwareinventar.
- stabile gehashte Geräte-, Datenträger-, Netzwerk- und Dateisystem-IDs beibehalten.
- CPU-, RAM-Modul- und GPU-Inventar-IDs um `id_source` ergänzt.
- WWN wird bereits über `lsblk` übernommen, soweit verfügbar, und als zusätzliches Identitätsmerkmal bzw. Fallback gespeichert.
- dynamische Mountpoints aus dem statischen Datenträgerinventar entfernt.
- `--legacy-json` und `--identity` bleiben verfügbar.
- keine API-Übertragung, Ampelbewertung oder Handlungsempfehlung ergänzt.

## 1.0.8 – 2026-08-22

- konfigurierbare Messintervalle über `/etc/wsittc-agent/config.toml`
- Standard: Systemmessung alle 5 Minuten, Datenträger-/SMART-/NVMe-Messung alle 120 Minuten
- Mindestintervalle: System 1 Minute, Datenträger 5 Minuten
- temporärer Wartungsmodus mit eigenen Intervallen und automatischem Ablauf
- `--maintenance 2h`, `--maintenance default`, `--maintenance-off` und `--schedule-status` ergänzt
- minütlicher systemd-Scheduler ersetzt starre 1-Minuten-/15-Minuten-Messtimer
- Scheduler führt nur fällige Messungen aus; keine Messung jede Minute
- bestehende Benutzerkonfiguration wird bei Updates nicht überschrieben
- alte Timer aus früheren 1.0.x-Versionen werden bei Installation sauber deaktiviert und entfernt
- manuelle `--record-fast`- und `--record-health`-Aufrufe bleiben kompatibel
- Tests für Standardkonfiguration, Parsing, Mindestintervalle, Wartungsablauf und Fälligkeitsprüfung ergänzt

## 1.0.7 – 2026-08-22

- aktuelle durchschnittliche CPU-Frequenz aus Linux `cpufreq` ergänzt, soweit verfügbar.
- RAM-Rohdaten um freien Speicher, Cache und Buffer erweitert.
- Swap-Rohdaten um freien Swap erweitert.
- Dateisystemberechnung auf Linux-/`df`-nahe Semantik korrigiert: `free`, `available`, `used` und Prozent werden getrennt und nachvollziehbar ausgegeben.
- Disk-I/O um Read/Write Time, I/O in Progress und Weighted I/O Time erweitert.
- Netzwerk um MAC-Adresse, Status, Carrier, Geschwindigkeit, MTU und RX/TX-Paketzähler erweitert.
- Disk-I/O und Netzwerk in den vollständigen `--json`-Snapshot aufgenommen.
- 24h-Rohhistorie um Paketdifferenzen sowie zusätzliche I/O-Zeitdifferenzen erweitert.
- Terminalausgabe zeigt System-, Disk-I/O- und Netzwerk-Rohwerte ohne Bewertung.
- Tests für Dateisystemsemantik und neue v1.0.7-JSON-Rohfelder ergänzt.
- keine Ampel, Grenzwertbewertung oder Handlungsempfehlung im Agenten ergänzt.

## 1.0.6 – 2026-08-22

- Firmware-Version und WWN werden soweit verfügbar als Datenträger-Inventardaten übernommen.
- technischer SMART-enabled-Zustand ergänzt.
- NVMe `Available Spare Threshold` ergänzt.
- NVMe Host Read Commands und Host Write Commands ergänzt.
- NVMe Controller Busy Time ergänzt.
- zusätzliche NVMe-Temperatursensoren werden als Rohwerte erfasst.
- vollständige ATA-SMART-Attributtabelle wird herstellerneutral strukturiert gespeichert.
- ATA-Rohattribute enthalten ID, Name, Value, Worst, Threshold, When Failed, Flags sowie numerischen und textuellen Rohwert, soweit vorhanden.
- zusätzliche ATA-Fehlerzähler 187, 188, 196 und 199 werden separat als Rohfelder ausgegeben.
- `--technical` zeigt bei ATA/SATA-Datenträgern die erfassten SMART-Rohattribute.
- keine lokalen Grenzwerte oder Hardwarebewertungen ergänzt; Auswertung bleibt Aufgabe von WS.ITTC.
- Tests für die neuen NVMe- und ATA-Rohfelder ergänzt.

## 1.0.5 – 2026-08-22

- NVMe-Textausgabe verwendet die technischen Rohwert-Bezeichnungen `Percentage Used` und `Available Spare` statt interpretierender deutscher Kurzbegriffe.

- Architekturtrennung eingeführt: Linux-Agent misst Rohwerte, WS.ITTC übernimmt zukünftig Bewertung und Handlungsempfehlungen.
- lokale Ampel-, Gesamtstatus- und Grenzwertlogik aus den aktuellen Messdaten entfernt.
- JSON-Felder `overall_status`, `status` und `reasons` entfernt.
- lokale 24h-Trendbewertung entfernt; `--history-24h` zeigt nur Messstatistiken und Zählerdifferenzen.
- CPU-Temperaturerkennung neu aufgebaut: nur bekannte CPU-hwmon-Quellen werden als CPU-Temperatur verwendet.
- Temperaturquelle, Sensorlabel und erkannte CPU-Sensoren werden strukturiert ausgegeben.
- NVMe-, Laufwerks-, GPU- und ACPI-Sensoren werden nicht mehr pauschal als CPU-Temperatur verwendet.
- externe Befehle (`uname`, `lscpu`, `lspci`, `lsblk`, `dmidecode`, `smartctl`) mit Zeitlimits abgesichert.
- Tests auf Rohdatenarchitektur und CPU-Sensorklassifizierung angepasst.
- `SMART PASSED/FAILED` bleibt als vom Gerät gemeldeter Rohwert erhalten.

## 1.0.4 – 2026-08-20

### Neu

- Hardware-Inventar im normalen Health-Check und im vollständigen JSON-Snapshot
- Hersteller und Gerätemodell über Linux-DMI/sysfs
- Mainboard- und BIOS-Informationen
- CPU-Hardwaredaten über `lscpu`: Modell, Architektur, Sockel, physische Kerne, logische CPUs, Threads pro Kern, maximale Frequenz und Virtualisierung
- RAM-Gesamtkapazität im Hardwarebereich
- optionale DIMM-/RAM-Moduldetails über `dmidecode`: Größe, Typ, Geschwindigkeit, Hersteller und Teilenummer
- GPU-/Display-Controller über `lspci` inklusive verwendetem Kernel-Treiber
- `--doctor` prüft jetzt zusätzlich `lspci` und `dmidecode`
- Installer ergänzt bei Bedarf die Debian-Pakete `pciutils` und `dmidecode`

### Verhalten

- Hardware-Inventardaten sind in 1.0.4 reine Informationswerte und beeinflussen die Ampel nicht.
- Die schnelle 1-Minuten-Historie bleibt unverändert schlank und liest das statische Hardware-Inventar nicht bei jedem Lauf erneut ein.
- Fehlen optionale Werkzeuge, bleibt der Agent funktionsfähig und weist nur auf eingeschränkte Hardwaredetails hin.

### Kompatibilität

- alle CLI-Parameter aus 1.0.3 bleiben erhalten
- vollständiges JSON erhält das zusätzliche Objekt `hardware`
- bestehende Historien bleiben lesbar

## 1.0.3 – 2026-08-15

### Neu

- zweistufige 24-Stunden-Aufzeichnung
  - `--record-fast`: Systemmessung für 60-Sekunden-Takt
  - `--record-health`: vollständiger SMART/NVMe-Health-Snapshot für 15-Minuten-Takt
- getrennte Historiedateien `fast.jsonl` und `health.jsonl`
- Datenträger-I/O aus `/proc/diskstats`
- Netzwerk RX/TX, Fehler und Drops aus `/proc/net/dev`
- 24h-Trendanalyse für CPU, Load, CPU-Temperatur, RAM, Swap und Dateisysteme
- 24h-I/O-Differenzen pro Blockgerät
- 24h-Netzwerk-Differenzen pro Interface
- NVMe Critical Warning im Basisdatensatz
- NVMe Error-Log-Einträge im Basisdatensatz
- NVMe Warning Temperature Time und Critical Composite Temperature Time
- Data Units Read/Written werden in verständliche Datenmengen umgerechnet
- 24h-Zählervergleich für Power-on Hours, Power Cycles, Unsafe Shutdowns, Media Errors und NVMe-Fehlerdaten
- neuer Unsafe Shutdown innerhalb des Analysefensters wird orange bewertet
- neuer Media Error oder neue kritische Temperaturzeit wird rot bewertet
- neue NVMe Error-Log-Einträge bzw. Warn-Temperaturzeit werden orange bewertet
- Laufzeitdarstellung lesbarer: Stunden/Tage statt immer Dezimaljahre
- ungemountete Laufwerke erhalten einen blauen Informationshinweis ohne Ampelverschlechterung
- neue systemd-Timer für 1 Minute und 15 Minuten

### Kompatibilität

- `--record` bleibt als Alias für `--record-health` erhalten.
- bestehende `health.jsonl` aus früheren 1.0.x-Versionen kann weiter ausgewertet werden.
- Installer deaktiviert den alten `wsittc-agent-record.timer` automatisch.

### Qualität

- zusätzliche Tests für NVMe-Erweiterungsfelder
- Test für Critical Warning → Rot
- Tests für 24h-Trendbewertung von Unsafe Shutdowns und Media Errors
- `go test ./...` und `go vet ./...` erfolgreich
