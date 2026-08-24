#!/usr/bin/env bash
set -euo pipefail

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "Bitte mit sudo starten: sudo ./install.sh" >&2
  exit 1
fi

BASE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$BASE_DIR"

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) BIN="dist/wsittc-agent-linux-amd64" ;;
  aarch64|arm64) BIN="dist/wsittc-agent-linux-arm64" ;;
  *) echo "Nicht unterstützte Architektur: $ARCH" >&2; exit 1 ;;
esac

if [[ ! -x "$BIN" ]]; then
  echo "Binary fehlt oder ist nicht ausführbar: $BIN" >&2
  exit 1
fi

# Paketintegrität vor der Installation prüfen.
if command -v sha256sum >/dev/null 2>&1 && [[ -f SHA256SUMS ]]; then
  if ! sha256sum --ignore-missing -c SHA256SUMS >/dev/null; then
    echo "SHA256-Prüfung fehlgeschlagen. Installation abgebrochen." >&2
    exit 1
  fi
  echo "Paketintegrität: SHA256 OK"
fi

# MVP-Zielplattformen dokumentieren. Debian/Ubuntu/Mint sind apt-basiert.
OS_ID="unknown"
OS_PRETTY="unbekannt"
OS_LIKE=""
if [[ -r /etc/os-release ]]; then
  # shellcheck disable=SC1091
  source /etc/os-release
  OS_ID="${ID:-unknown}"
  OS_PRETTY="${PRETTY_NAME:-$OS_ID}"
  OS_LIKE="${ID_LIKE:-}"
fi
if [[ "$OS_ID" != "debian" && "$OS_ID" != "ubuntu" && "$OS_ID" != "linuxmint" && "$OS_LIKE" != *debian* && "$OS_LIKE" != *ubuntu* ]]; then
  echo "Hinweis: $OS_PRETTY ist noch keine validierte MVP-Zielplattform."
fi

MISSING_PKGS=()
command -v smartctl >/dev/null 2>&1 || MISSING_PKGS+=(smartmontools)
command -v lspci >/dev/null 2>&1 || MISSING_PKGS+=(pciutils)
command -v dmidecode >/dev/null 2>&1 || MISSING_PKGS+=(dmidecode)
command -v lsblk >/dev/null 2>&1 || MISSING_PKGS+=(util-linux)

if (( ${#MISSING_PKGS[@]} > 0 )); then
  if ! command -v apt-get >/dev/null 2>&1; then
    echo "Benötigte Pakete fehlen (${MISSING_PKGS[*]}), aber apt-get ist nicht verfügbar." >&2
    exit 1
  fi
  echo "Installiere benötigte Hardware-Werkzeuge: ${MISSING_PKGS[*]} ..."
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y "${MISSING_PKGS[@]}"
fi

install -m 0755 "$BIN" /usr/local/bin/wsittc-agent
install -d -m 0750 /var/lib/wsittc-agent/history
install -d -m 0750 /var/lib/wsittc-agent/outbox
install -d -m 0750 /var/lib/wsittc-agent/outbox/failed
install -d -m 0750 /var/lib/wsittc-agent/policy
install -d -m 0755 /usr/local/share/doc/wsittc-agent
install -d -m 0755 /etc/wsittc-agent
install -m 0644 README.md /usr/local/share/doc/wsittc-agent/README.md
install -m 0644 SCHEMA.md /usr/local/share/doc/wsittc-agent/SCHEMA.md
install -m 0644 TRANSPORT.md /usr/local/share/doc/wsittc-agent/TRANSPORT.md
[[ -f MVP_TEST.md ]] && install -m 0644 MVP_TEST.md /usr/local/share/doc/wsittc-agent/MVP_TEST.md

# Benutzerkonfiguration bei Updates niemals überschreiben.
if [[ ! -e /etc/wsittc-agent/config.toml ]]; then
  install -m 0644 config.toml /etc/wsittc-agent/config.toml
  echo "Standardkonfiguration angelegt: /etc/wsittc-agent/config.toml"
else
  echo "Vorhandene Konfiguration bleibt erhalten: /etc/wsittc-agent/config.toml"
fi

# Transportsektion bei älteren Konfigurationen ergänzen; bestehende Werte nie ersetzen.
if ! grep -Eq '^[[:space:]]*\[transport\][[:space:]]*$' /etc/wsittc-agent/config.toml; then
  cat >> /etc/wsittc-agent/config.toml <<'EOC'

[transport]
enabled = false
endpoint = ""
token_file = "/etc/wsittc-agent/agent.token"
timeout = "15s"
batch_size = 20
EOC
  echo "Transportkonfiguration ergänzt (standardmäßig deaktiviert)."
fi

# Konfiguration vor dem Start des Schedulers validieren.
/usr/local/bin/wsittc-agent --check-config --config /etc/wsittc-agent/config.toml

# Token-Datei nie überschreiben.
if [[ ! -e /etc/wsittc-agent/agent.token ]]; then
  install -m 0600 /dev/null /etc/wsittc-agent/agent.token
else
  chmod 0600 /etc/wsittc-agent/agent.token
fi

# Alte Timer aus früheren 1.0.x-Versionen sauber ablösen.
for timer in wsittc-agent-record.timer wsittc-agent-fast.timer wsittc-agent-health.timer; do
  systemctl disable --now "$timer" 2>/dev/null || true
done
rm -f \
  /etc/systemd/system/wsittc-agent-record.timer \
  /etc/systemd/system/wsittc-agent-record.service \
  /etc/systemd/system/wsittc-agent-fast.timer \
  /etc/systemd/system/wsittc-agent-fast.service \
  /etc/systemd/system/wsittc-agent-health.timer \
  /etc/systemd/system/wsittc-agent-health.service

systemctl disable --now wsittc-agent-scheduler.timer 2>/dev/null || true
systemctl stop wsittc-agent-scheduler.service 2>/dev/null || true

install -m 0644 systemd/wsittc-agent-scheduler.service /etc/systemd/system/wsittc-agent-scheduler.service
install -m 0644 systemd/wsittc-agent-scheduler.timer /etc/systemd/system/wsittc-agent-scheduler.timer
systemctl daemon-reload
systemctl enable --now wsittc-agent-scheduler.timer

if ! systemctl is-enabled --quiet wsittc-agent-scheduler.timer || ! systemctl is-active --quiet wsittc-agent-scheduler.timer; then
  echo "Scheduler konnte nicht aktiviert werden." >&2
  exit 1
fi

# Erstinventar und erste fällige Messung lokal erzeugen. Fehler werden sichtbar,
# verhindern aber nicht, dass eine ansonsten funktionsfähige Installation bestehen bleibt.
/usr/local/bin/wsittc-agent --queue-inventory --config /etc/wsittc-agent/config.toml --outbox-dir /var/lib/wsittc-agent/outbox || \
  echo "Hinweis: Erstinventar konnte nicht gepuffert werden." >&2
/usr/local/bin/wsittc-agent --run-scheduled --config /etc/wsittc-agent/config.toml --history-dir /var/lib/wsittc-agent/history --outbox-dir /var/lib/wsittc-agent/outbox || \
  echo "Hinweis: Erste Scheduler-Messung konnte nicht vollständig ausgeführt werden." >&2

echo
echo "WS.ITTC Linux Agent v1.0.13 wurde installiert."
echo "System:              $OS_PRETTY"
echo "Normalbetrieb:       System 5m / Datenträger 120m (Standard)"
echo "Konfiguration:       /etc/wsittc-agent/config.toml"
echo "Konfiguration prüfen: sudo wsittc-agent --check-config"
echo "Betriebsprüfung:     sudo wsittc-agent --doctor"
echo "Zeitplan anzeigen:   sudo wsittc-agent --schedule-status"
echo "Wartung 2 Stunden:   sudo wsittc-agent --maintenance 2h"
echo "Wartung beenden:     sudo wsittc-agent --maintenance-off"
echo "Timer prüfen:        systemctl status wsittc-agent-scheduler.timer"
echo "IDs prüfen:          sudo wsittc-agent --identity"
echo "Outbox prüfen:       sudo wsittc-agent --outbox-status"
echo "Übertragung starten: sudo wsittc-agent --sync-now"
echo "Policy prüfen:        sudo wsittc-agent --policy-status"
