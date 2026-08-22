# WS.ITTC Linux Agent v1.0.12.1 – MVP-Abnahmetest

Der MVP-Test prüft Installation und Betrieb ohne eine produktive WS.ITTC-API vorauszusetzen.

## 1. Version

```bash
sudo wsittc-agent --version
```

Erwartung: `WS.ITTC Linux Agent 1.0.12.1`

## 2. Konfiguration

```bash
sudo wsittc-agent --check-config
```

Erwartung: `Konfiguration OK`.

## 3. Betriebsprüfung

```bash
sudo wsittc-agent --doctor
```

Erwartung: `0 Fehler`. Hinweise sind zulässig, beispielsweise bei deaktiviertem Transport.

## 4. Scheduler

```bash
systemctl status wsittc-agent-scheduler.timer --no-pager
```

Erwartung: `active (waiting)` und ein nächster Trigger.

## 5. Outbox

```bash
sudo wsittc-agent --outbox-status
```

Messungen müssen lokal gepuffert werden, auch wenn der Transport deaktiviert oder nicht erreichbar ist.

## 6. Wartungsmodus

```bash
sudo wsittc-agent --maintenance 2m
sudo wsittc-agent --schedule-status
```

Erwartung: `Wartung`, System 1m, Datenträger 10m. Nach Ablauf automatischer Rückfall auf 5m/120m.

## 7. Detaildiagnose

```bash
sudo wsittc-agent --json-system | jq '{mode,detail_level,diagnostics}'
```

Im Wartungsmodus: `detail_level: detailed` und `journal_events` als Array.

## 8. Offline-Test

Bei deaktiviertem Transport:

```bash
sudo wsittc-agent --sync-now
sudo wsittc-agent --outbox-status
```

Die Outbox darf dadurch nicht kleiner werden.

## Regressionstest 1.0.12.1 – Compact vs. Detailed

Normalbetrieb prüfen:

```bash
sudo wsittc-agent --json-system | jq '.measurements.network, .measurements.disk_io, .measurements.memory'
```

Im Compact-Modus dürfen bewusst nicht erhobene Detailfelder wie `rx_packets`, `tx_packets`, `reads_completed`, `cached_bytes` nicht als künstliche `0` erscheinen.

Im Wartungsmodus müssen dieselben Detailfelder vorhanden sein; echte gemessene Nullwerte bleiben dabei ausdrücklich `0`.
