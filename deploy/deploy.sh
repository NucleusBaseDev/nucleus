#!/usr/bin/env bash
# Builds Nucleus for linux/amd64 and installs or updates it on a VM over SSH.
# Safe to run again: every step checks before it changes anything.
#
#   deploy/deploy.sh <ssh-target> <domain>
#   NUCLEUS_SSH=user@host NUCLEUS_DOMAIN=nucleus.example.com deploy/deploy.sh
#
# Extra ssh/scp options (for example -i <key>) go in NUCLEUS_SSH_OPTS. The
# target user needs passwordless sudo. Nothing host-specific is kept in the
# repository.
set -euo pipefail

target=${1:-${NUCLEUS_SSH:-}}
domain=${2:-${NUCLEUS_DOMAIN:-}}
if [[ -z $target || -z $domain ]]; then
  echo "usage: $0 <ssh-target> <domain>   (or NUCLEUS_SSH and NUCLEUS_DOMAIN)" >&2
  exit 2
fi
if [[ ! $domain =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$ ]]; then
  echo "domain must be a lowercase DNS name such as nucleus.example.com: $domain" >&2
  exit 2
fi
# shellcheck disable=SC2206 # options are meant to split
ssh_opts=(${NUCLEUS_SSH_OPTS:-})

repo=$(cd "$(dirname "$0")/.." && pwd)
bin="$repo/bin/nucleus-linux-amd64"

echo "==> building linux/amd64 binary"
(cd "$repo" && GOOS=linux GOARCH=amd64 make build BIN="bin/nucleus-linux-amd64")

echo "==> copying to $target"
stage=$(ssh ${ssh_opts[@]+"${ssh_opts[@]}"} "$target" mktemp -d)
scp -q ${ssh_opts[@]+"${ssh_opts[@]}"} "$bin" "$repo/deploy/nucleus.service" "$target:$stage/"

echo "==> installing"
ssh ${ssh_opts[@]+"${ssh_opts[@]}"} "$target" sudo bash -s -- "$stage" "$domain" <<'REMOTE'
set -euo pipefail
stage=$1 domain=$2

# 1 GB swap: the host has about 1 GB of RAM and none by default.
if ! swapon --show=NAME --noheadings | grep -qx /swapfile; then
  if [[ ! -f /swapfile ]]; then
    dd if=/dev/zero of=/swapfile bs=1M count=1024 status=none
    chmod 600 /swapfile
    mkswap /swapfile >/dev/null
  fi
  swapon /swapfile
fi
grep -q '^/swapfile ' /etc/fstab || echo '/swapfile none swap defaults 0 0' >>/etc/fstab

id nucleus >/dev/null 2>&1 || useradd --system --no-create-home --home-dir /var/lib/nucleus --shell /sbin/nologin nucleus

install -d -m 0755 /etc/nucleus
env_file=/etc/nucleus/nucleus.env
want="NUCLEUS_DOMAIN=$domain"
touch "$env_file"
# Replace or append only the domain line; other settings the owner added stay.
if ! grep -qx "$want" "$env_file"; then
  if grep -q '^NUCLEUS_DOMAIN=' "$env_file"; then
    sed -i "s|^NUCLEUS_DOMAIN=.*|$want|" "$env_file"
  else
    printf '%s\n' "$want" >>"$env_file"
  fi
fi
chown root:nucleus "$env_file"
chmod 0640 "$env_file"

install -m 0755 "$stage/nucleus-linux-amd64" /usr/local/bin/nucleus
install -m 0644 "$stage/nucleus.service" /etc/systemd/system/nucleus.service
rm -rf "$stage"

if systemctl is-active --quiet firewalld; then
  changed=
  for svc in http https; do
    if ! firewall-cmd --permanent --query-service="$svc" >/dev/null; then
      firewall-cmd --permanent --add-service="$svc" >/dev/null
      changed=1
    fi
  done
  [[ -n $changed ]] && firewall-cmd --reload >/dev/null
fi

systemctl daemon-reload
systemctl enable --quiet nucleus
systemctl restart nucleus

# Wait for :80 to answer with the redirect (the app itself is HTTPS only).
for _ in $(seq 1 30); do
  code=$(curl -s -o /dev/null -w '%{http_code}' -H "Host: $domain" http://127.0.0.1/healthz || true)
  [[ $code == 308 ]] && break
  sleep 1
done
if [[ $code != 308 ]]; then
  echo "nucleus did not come up (http :80 answered $code)" >&2
  journalctl -u nucleus -n 30 --no-pager >&2
  exit 1
fi
echo "nucleus $(/usr/local/bin/nucleus version) is running"
REMOTE

echo "==> checking https://$domain/healthz"
# The first certificate is issued on the first HTTPS request, so allow time.
# --resolve sends the request to the VM itself, whatever DNS says locally.
for _ in $(seq 1 12); do
  if ssh ${ssh_opts[@]+"${ssh_opts[@]}"} "$target" curl -sf --max-time 20 --resolve "$domain:443:127.0.0.1" "https://$domain/healthz" >/dev/null; then
    echo "==> ok: https://$domain is serving with a valid certificate"
    exit 0
  fi
  sleep 5
done
echo "https://$domain/healthz did not answer with a valid certificate." >&2
echo "Check that DNS points at the VM (DNS only, not proxied) and ports 80 and 443 are open:" >&2
echo "  ssh $target sudo journalctl -u nucleus -n 50" >&2
exit 1
