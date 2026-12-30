#!/usr/bin/env bash
# Makes a Proxmox VE container with Guildhall in it, by the Community Scripts wizard. docs/install-proxmox.md has the command.
set -euo pipefail

if [[ $EUID != 0 ]] || ! command -v pveversion >/dev/null; then
  echo "Run this as root on a Proxmox VE host." >&2
  exit 1
fi

# The wizard is theirs, at the revision this was tested with. The scripts it runs are Guildhall's own.
export COMMUNITY_SCRIPTS_URL="${COMMUNITY_SCRIPTS_URL:-https://raw.githubusercontent.com/Bochlab/guildhall/v0.3.0-rc.1/deploy/proxmox}"
export REPO_SOURCE=external REPO_SLUG=Bochlab/guildhall # or the wizard may take these for its own test builds, which always send data
export COMMUNITY_SCRIPTS_CORE_URL="https://raw.githubusercontent.com/community-scripts/core/1f3cda418c0db6e48905da7db0d7601e1f1f8d27"
# The wizard reads /etc/timezone, which a host on UTC may not have.
if [[ ! -e /etc/timezone && /etc/localtime -ef /usr/share/zoneinfo/Etc/UTC ]]; then
  export var_timezone="${var_timezone:-UTC}"
fi
cd /
script=$(curl -fsSL --retry 3 "$COMMUNITY_SCRIPTS_URL/ct/guildhall.sh")
exec bash -c "$script"
