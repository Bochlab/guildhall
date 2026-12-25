#!/usr/bin/env bash

# Copyright (c) 2021-2026 community-scripts ORG
# Author: Guildhall contributors
# License: MIT | https://github.com/community-scripts/DevScripts/raw/main/LICENSE
# Source: https://github.com/Bochlab/guildhall

source /dev/stdin <<<"$FUNCTIONS_FILE_PATH"
color
verb_ip6
catch_errors
setting_up_container
network_check
update_os

msg_info "Installing Dependencies"
$STD apt-get install -y openssl
msg_ok "Installed Dependencies"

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
fetch_guildhall

msg_info "Installing Guildhall"
$STD bash /opt/guildhall/install.sh
echo "${GUILDHALL_TAG#v}" >"$HOME/.guildhall" # the wizard compares this with the latest release
msg_ok "Installed Guildhall"

motd_ssh
# The login banner would call this a test build by Community Scripts, who did not make it.
sed -i '/DEVELOPMENT version/d; /DevScripts/d; /Provided by/d; s/ - DEV Repository//' /etc/motd /etc/profile.d/00_lxc-details.sh 2>/dev/null || true
customize
cleanup_lxc
