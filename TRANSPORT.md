# WS.ITTC Linux Agent 1.0.13 – Transport, Outbox und Policy Control

## Policy Control in Agent v1.0.13

Der normale Transportfluss bleibt der Ausgangspunkt:

```text
POST /api/v1/agent/messages
  -> optionaler Policy Hint in Response-Headern
  -> höchstens ein Policy-Abgleich pro Sync-Lauf
  -> optional GET /api/v1/agent/policy
  -> POST /api/v1/agent/policy/report
```

Nur erfolgreiche Requests mit individuellem Device Token liefern optional `X-WSITTC-Desired-Policy-Version` und `X-WSITTC-Policy-ETag`. Fehlende Header, insbesondere bei Legacy Tokens, sind kein Fehler. Ein vorhandenes lokales ETag wird als `If-None-Match` gesendet; `304 Not Modified` verändert die aktive Policy nicht.

Der Download enthält `schema_version`, `policy_version`, `policy_hash`, `generated_at`, `next_check_seconds` und `policy`. Der Agent prüft Schema, Version, sämtliche Werte und den SHA-256-Hash über die exakt in Serverfeldreihenfolge serialisierte Policy-Struktur. Reports verwenden `policy_version`, `policy_hash`, `status`, `reported_at` und `error`; zulässig sind `applied`, `rejected` und `error`.

Ein fehlgeschlagener Report rollt eine lokal erfolgreich aktivierte Policy nicht zurück. Er wird ohne Token oder Secrets in `state.json` als Pending Report gespeichert und beim nächsten erfolgreichen Policy-Kontakt wiederholt.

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
