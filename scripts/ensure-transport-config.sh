#!/usr/bin/env bash
set -euo pipefail

config_path="${1:?Aufruf: ensure-transport-config.sh CONFIG_PFAD}"

# Akzeptiert auch eine gültige TOML-Inline-Kommentierung der Tabellenzeile und
# CRLF-Dateien. Der Inhalt einer vorhandenen Tabelle bleibt bytegenau erhalten.
if awk '
  /^[[:space:]]*\[transport\][[:space:]]*(#[^\r\n]*)?\r?$/ { found = 1 }
  END { exit(found ? 0 : 1) }
' "$config_path"; then
  exit 0
fi

cat >> "$config_path" <<'EOC'

[transport]
enabled = false
endpoint = ""
token_file = "/etc/wsittc-agent/agent.token"
timeout = "15s"
batch_size = 20
EOC
