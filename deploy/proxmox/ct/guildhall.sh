#!/usr/bin/env bash
_CS_DEFAULT_URL="https://raw.githubusercontent.com/community-scripts/DevScripts/main"
_cs_boot="${COMMUNITY_SCRIPTS_CORE_DIR:-$(dirname "${BASH_SOURCE[0]}")/../../core}/core/build.func"
source "$_cs_boot" 2>/dev/null || source <(curl -fsSL "${COMMUNITY_SCRIPTS_CORE_URL:-https://raw.githubusercontent.com/community-scripts/core/main}/core/build.func")
# Copyright (c) 2021-2026 community-scripts ORG
# Author: Guildhall contributors
# License: MIT | https://github.com/community-scripts/DevScripts/raw/main/LICENSE
# Source: https://github.com/Bochlab/guildhall

APP="Guildhall"
var_tags="${var_tags:-learning;security}"
var_cpu="${var_cpu:-1}"
var_ram="${var_ram:-1024}"
var_disk="${var_disk:-4}"
var_os="${var_os:-debian}"
var_version="${var_version:-13}"
var_arm64="${var_arm64:-yes}"
var_unprivileged="${var_unprivileged:-1}"

header_info "$APP"
variables
color
catch_errors

# The wizard's own download helper checks no file, so this compares the release with its checksums.txt. When they differ,
# nothing is replaced. The same function is in ct/guildhall.sh and install/guildhall-install.sh, which run on their own.
function fetch_guildhall() {
  local url=https://github.com/Bochlab/guildhall/releases tag tmp archive
  archive="guildhall_linux_$(arch_resolve).tar.gz"
  tag=${CHECK_UPDATE_RELEASE:-${APPLICATION_VERSION:-}} # what the update found, or var_appversion of an install
  if [[ -z $tag ]]; then
    tag=$(curl --proto '=https' -fsSIL --retry 3 -o /dev/null -w '%{url_effective}' "$url/latest")
    tag=${tag##*/}
  fi
  if [[ $tag != v* ]]; then # there are only prereleases so far
    tag=$(curl --proto '=https' -fsSL --retry 3 "https://api.github.com/repos/Bochlab/guildhall/releases?per_page=1" | sed -n 's/^ *"tag_name": "\(v[^"]*\)".*/\1/p')
  fi
  [[ -n $tag ]] || { msg_error "GitHub names no release of Guildhall. Try again later."; exit 1; }
  tmp=$(mktemp -d)
  msg_info "Downloading Guildhall $tag"
  curl --proto '=https' -fsSL --retry 3 -o "$tmp/$archive" "$url/download/$tag/$archive"
  curl --proto '=https' -fsSL --retry 3 -o "$tmp/checksums.txt" "$url/download/$tag/checksums.txt"
  if ! (cd "$tmp" && awk -v file="$archive" '$2 == file' checksums.txt | sha256sum --check --strict --status -); then
    rm -rf "$tmp"
    msg_error "The download does not match its checksum. Nothing was changed. Try again later."
    exit 1
  fi
  rm -rf /opt/guildhall
  mkdir -p /opt/guildhall
  tar --no-same-owner --strip-components=1 -xzf "$tmp/$archive" -C /opt/guildhall
  rm -rf "$tmp"
  GUILDHALL_TAG=$tag
  msg_ok "Downloaded Guildhall $tag"
}

function update_script() {
  header_info
  check_container_storage
  check_container_resources

  if [[ ! -x /usr/local/libexec/guildhall || ! -f /etc/guildhall/guildhall.env ]]; then
    msg_error "No Guildhall installation found!"
    exit 1
  fi

  exec 9>/run/guildhall-update.lock
  if ! flock -n 9; then
    msg_error "Another update is running."
    exit 1
  fi

  if check_for_gh_release "guildhall" "Bochlab/guildhall"; then
    fetch_guildhall

    msg_info "Backing up Guildhall"
    local work backup
    # A failed or partial backup never lies beside the complete ones. The lock says that no other run needs what is left.
    rm -rf -- /root/.guildhall.????????
    work=$(umask 077 && mktemp -d /root/.guildhall.XXXXXXXX)
    if ! (umask 077 && /usr/local/bin/guildhall backup >"$work/data.tar.gz" &&
      tar -czf "$work/settings.tar.gz" -C /etc guildhall && tar -tzf "$work/data.tar.gz" >/dev/null); then
      rm -rf -- "$work"
      msg_error "The backup failed, so Guildhall was not updated. Is the disk full?"
      exit 1
    fi
    backup=/root/guildhall-backup.${work##*.}
    mv -T "$work" "$backup"
    msg_ok "Backed up Guildhall in $backup. Keep both files private"

    if (($(df -B1 --output=avail /usr/local/libexec | tail -1) <= $(stat -c %s /opt/guildhall/guildhall))); then
      msg_error "The disk has no room for the new program, so Guildhall was not updated."
      exit 1
    fi

    msg_info "Updating Guildhall"
    $STD bash /opt/guildhall/install.sh
    echo "${GUILDHALL_TAG#v}" >"$HOME/.guildhall" # the wizard compares this with the latest release
    msg_ok "Updated Guildhall"
  fi
  exit
}

start
build_container
description

msg_ok "Completed Successfully!\n"
echo -e "${CREATING}${GN}${APP} setup has been successfully initialized!${CL}"
echo -e "${INFO}${YW}Show the setup token with${CL} pct exec ${CTID} -- /usr/local/bin/guildhall setup-token"
echo -e "${INFO}${YW}Then open this address and enter it. The browser warns once about the certificate:${CL}"
echo -e "${GATEWAY}${BGN}https://${IP}:8080${CL}"
