# Runs on the VM as root: bash -s -- <domain>. Puts back the binary that
# install.sh kept, restarts the service and waits for it to answer.
set -euo pipefail
domain=$1

if [[ ! -x /usr/local/bin/nucleus.prev ]]; then
  echo "no previous binary to roll back to" >&2
  exit 1
fi
install -m 0755 /usr/local/bin/nucleus.prev /usr/local/bin/nucleus
systemctl restart nucleus

for _ in $(seq 1 30); do
  code=$(curl -s -o /dev/null -w '%{http_code}' -H "Host: $domain" http://127.0.0.1/healthz || true)
  [[ $code == 308 ]] && break
  sleep 1
done
if [[ $code != 308 ]]; then
  echo "the previous binary did not come up either (http :80 answered $code)" >&2
  log=$(journalctl -u nucleus -n 200 --no-pager 2>&1 || true)
  printf "%s\n" "$log" | tail -n 30 >&2
  # dev deploy looks for this line: the new binary already migrated the data.
  if grep -q 'is newer than this binary' <<<"$log"; then
    echo "schema-newer: the data on this VM is newer than the previous binary supports" >&2
  fi
  exit 1
fi
echo "nucleus $(/usr/local/bin/nucleus version) is running"
