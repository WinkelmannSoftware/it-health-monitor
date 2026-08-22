#!/usr/bin/env bash
set -euo pipefail

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  echo "Bitte mit sudo starten: sudo ./uninstall.sh" >&2
  exit 1
fi

for timer in wsittc-agent-scheduler.timer wsittc-agent-fast.timer wsittc-agent-health.timer wsittc-agent-record.timer; do
  systemctl disable --now "$timer" 2>/dev/null || true
done

rm -f \
  /etc/systemd/system/wsittc-agent-scheduler.timer \
  /etc/systemd/system/wsittc-agent-scheduler.service \
  /etc/systemd/system/wsittc-agent-fast.timer \
  /etc/systemd/system/wsittc-agent-fast.service \
  /etc/systemd/system/wsittc-agent-health.timer \
  /etc/systemd/system/wsittc-agent-health.service \
  /etc/systemd/system/wsittc-agent-record.timer \
  /etc/systemd/system/wsittc-agent-record.service \
  /usr/local/bin/wsittc-agent

systemctl daemon-reload

echo "WS.ITTC Linux Agent wurde entfernt."
echo "Historie, Outbox, Agent-Token und /etc/wsittc-agent/config.toml wurden absichtlich nicht gelöscht."
