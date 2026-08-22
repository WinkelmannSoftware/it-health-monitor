# WS.ITTC Linux Agent 1.0.11 – Transport und Outbox

## Prinzip

1. messen
2. lokale Historie schreiben
3. WS.ITTC-Schema-Nachricht atomar in die Outbox schreiben
4. optional an die konfigurierte WS.ITTC-API senden
5. nur bei HTTP 2xx aus der Outbox löschen

Damit bleiben Messungen bei fehlender Internetverbindung, Serverwartung oder API-Fehlern erhalten.

## Verzeichnisse

- Historie: `/var/lib/wsittc-agent/history`
- Outbox: `/var/lib/wsittc-agent/outbox`
- Konfiguration: `/etc/wsittc-agent/config.toml`
- Agent-Token: `/etc/wsittc-agent/agent.token`

## CLI

```bash
sudo wsittc-agent --outbox-status
sudo wsittc-agent --queue-inventory
sudo wsittc-agent --sync-now
```

## Sicherheit

Externe API-Endpunkte müssen HTTPS verwenden. HTTP wird vom Agenten ausschließlich für `localhost` zugelassen, um lokale Entwicklungstests durchführen zu können. Das Agent-Token wird getrennt von den Messdaten gespeichert.
