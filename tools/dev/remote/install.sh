# Runs on the VM as root: bash -s -- <stage> <domain>. Installs or updates
# Nucleus from the staged binary and unit. Safe to run again. It installs no
# packages. The previous binary is kept as /usr/local/bin/nucleus.prev so
# rollback.sh can restore it.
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

if [[ -x /usr/local/bin/nucleus ]]; then
  cp -p /usr/local/bin/nucleus /usr/local/bin/nucleus.prev
  echo "previous: nucleus $(/usr/local/bin/nucleus.prev version)"
fi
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
