#!/usr/bin/env bash
set -euo pipefail

REPO="WinkelmannSoftware/it-health-monitor"
VERSION_FILE_URL="https://raw.githubusercontent.com/${REPO}/main/VERSION"

echo "=============================================="
echo " WS.ITTC | IT - Health - Monitor"
echo " GitHub Installer"
echo "=============================================="
echo

if [[ "${EUID}" -ne 0 ]]; then
    echo "FEHLER: Der Installer muss mit sudo/root ausgeführt werden."
    echo "Beispiel:"
    echo "  sudo bash install-from-github.sh"
    exit 1
fi

for cmd in curl unzip sha256sum awk find; do
    if ! command -v "${cmd}" >/dev/null 2>&1; then
        echo "FEHLER: Benötigtes Programm '${cmd}' wurde nicht gefunden."
        exit 1
    fi
done

VERSION="${ITHM_VERSION:-}"

if [[ -z "${VERSION}" ]]; then
    echo "Ermittle aktuelle IT-Health-Monitor-Version ..."
    VERSION="$(curl -fsSL "${VERSION_FILE_URL}" | tr -d '[:space:]')"
fi

if [[ -z "${VERSION}" ]]; then
    echo "FEHLER: Version konnte nicht ermittelt werden."
    exit 1
fi

TAG="v${VERSION}"
ASSET="it-health-monitor-linux-v${VERSION}.zip"
CHECKSUM="${ASSET}.sha256"

RELEASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

echo
echo "Installiere:"
echo "  WS.ITTC | IT - Health - Monitor v${VERSION}"
echo
echo "Repository:"
echo "  https://github.com/${REPO}"
echo

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "Lade Release herunter ..."
curl -fL --retry 3 \
    -o "${TMP_DIR}/${ASSET}" \
    "${RELEASE_URL}/${ASSET}"

echo "Lade SHA256-Prüfsumme herunter ..."
curl -fL --retry 3 \
    -o "${TMP_DIR}/${CHECKSUM}" \
    "${RELEASE_URL}/${CHECKSUM}"

EXPECTED_SHA="$(awk 'NR==1 {print $1}' "${TMP_DIR}/${CHECKSUM}")"
ACTUAL_SHA="$(sha256sum "${TMP_DIR}/${ASSET}" | awk '{print $1}')"

if [[ -z "${EXPECTED_SHA}" || "${EXPECTED_SHA}" != "${ACTUAL_SHA}" ]]; then
    echo
    echo "FEHLER: SHA256-Prüfung fehlgeschlagen."
    echo "Erwartet: ${EXPECTED_SHA:-unbekannt}"
    echo "Ermittelt: ${ACTUAL_SHA}"
    exit 1
fi

echo "SHA256-Prüfung: OK"

mkdir -p "${TMP_DIR}/release"

echo "Entpacke Release ..."
unzip -q "${TMP_DIR}/${ASSET}" -d "${TMP_DIR}/release"

INSTALL_SCRIPT="$(find "${TMP_DIR}/release" -maxdepth 3 -type f -name install.sh -print -quit)"

if [[ -z "${INSTALL_SCRIPT}" ]]; then
    echo "FEHLER: install.sh wurde im Release nicht gefunden."
    exit 1
fi

chmod +x "${INSTALL_SCRIPT}"

echo "Starte Installation ..."
bash "${INSTALL_SCRIPT}"

echo
echo "=============================================="
echo " Installation abgeschlossen"
echo "=============================================="

if command -v wsittc-agent >/dev/null 2>&1; then
    echo
    wsittc-agent --version
fi
