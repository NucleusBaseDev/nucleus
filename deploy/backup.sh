#!/usr/bin/env bash
# Takes a Nucleus backup on a VM over SSH and copies it to a local folder.
# Runs on macOS (bash 3.2) and Linux; the Windows twin is deploy/backup.ps1.
#
#   deploy/backup.sh <ssh-target> <local-folder>
#
# Extra ssh/scp options (for example -i <key>) go in NUCLEUS_SSH_OPTS. It is
# split on spaces, so no value may contain one; give a port as -o Port=N, not
# -p (scp spells it -P). The target user needs passwordless sudo, as for
# deploy/deploy.sh. Nothing is
# installed on the VM: it runs `nucleus backup` as the nucleus user into a
# fresh temporary folder while the service keeps running, copies the set to
# <local-folder>/<set name>/, checks every SHA-256 against the manifest and
# always deletes the VM copy.
set -euo pipefail

if [[ $# -ne 2 || -z $1 || -z $2 ]]; then
  echo "usage: $0 <ssh-target> <local-folder>" >&2
  exit 2
fi
target=$1
dest=$2
# Split on spaces with globbing off, so a * or ? in an option stays as is.
set -f
# shellcheck disable=SC2206 # options are meant to split
ssh_opts=(${NUCLEUS_SSH_OPTS:-})
set +f
rssh() { ssh ${ssh_opts[@]+"${ssh_opts[@]}"} "$target" "$@"; }

mkdir -p "$dest"
dest=$(cd "$dest" && pwd)

if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$@"; }
elif command -v shasum >/dev/null 2>&1; then
  sha() { shasum -a 256 "$@"; }
else
  echo "neither sha256sum nor shasum is available" >&2
  exit 1
fi

# The cleanup is in place before the VM folder exists, and deletes only a
# path that is a mktemp folder.
tmp_re='^/tmp/tmp\.[A-Za-z0-9]+$'
tmp=
local_copy=
verified=
cleanup() {
  status=$?
  if [[ $tmp =~ $tmp_re ]]; then
    if ! rssh sudo rm -rf "$tmp"; then
      echo "could not delete $tmp on the VM; remove it by hand" >&2
      status=1
    fi
  elif [[ -n $tmp ]]; then
    echo "the VM answered mktemp with an unexpected path; nothing deleted: $tmp" >&2
  fi
  if [[ -z $verified && -n $local_copy && -d $local_copy ]]; then
    rm -rf "$local_copy"
    echo "removed the unverified local copy $local_copy" >&2
  fi
  exit $status
}
trap cleanup EXIT
trap 'exit 130' INT TERM

echo "==> taking the backup on $target"
tmp=$(rssh sudo mktemp -d | tr -d '\r' | tail -n 1)
if [[ ! $tmp =~ $tmp_re ]]; then
  echo "unexpected temporary folder from the VM: $tmp" >&2
  exit 1
fi

# The set is written as nucleus (the data folder's owner), then handed to the
# SSH user so scp can read it.
set_path=$(rssh "sudo chown nucleus:nucleus $tmp && sudo chmod 0700 $tmp &&
  sudo -u nucleus /usr/local/bin/nucleus backup --data /var/lib/nucleus --out $tmp &&
  sudo chown -R \$(id -un) $tmp" | tr -d '\r' | tail -n 1)
name=${set_path##*/}
if [[ $set_path != "$tmp/$name" || ! $name =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}_[0-9]{2}-[0-9]{2}-[0-9]{2}$ ]]; then
  echo "nucleus backup did not print a set path: $set_path" >&2
  exit 1
fi
if [[ -e $dest/$name ]]; then
  echo "$dest/$name already exists" >&2
  exit 1
fi

echo "==> copying $name to $dest"
local_copy=$dest/$name
scp -q -rp ${ssh_opts[@]+"${ssh_opts[@]}"} "$target:$set_path" "$local_copy"
chmod -R go-rwx "$local_copy"

echo "==> checking every file against the manifest"
manifest=$local_copy/manifest.json
if [[ ! -f $manifest ]]; then
  echo "the copy has no manifest.json" >&2
  exit 1
fi
# manifest.json holds one field per line: "path": "...", then "sha256": "...".
sums=$(awk -F'"' '/^ *"path": /{p=$4} /^ *"sha256": /{print $4 "  " p}' "$manifest")
listed=$(printf '%s\n' "$sums" | grep -c . || true)
present=$(cd "$local_copy" && find . -type f ! -path ./manifest.json | grep -c . || true)
if [[ $listed -eq 0 || $listed -ne $present ]]; then
  echo "the manifest lists $listed files but the copy holds $present" >&2
  exit 1
fi
if ! check=$(cd "$local_copy" && printf '%s\n' "$sums" | sha -c - 2>&1); then
  printf '%s\n' "$check" | grep -v ': OK$' >&2
  echo "the copy does not match its manifest" >&2
  exit 1
fi

verified=1
echo "==> ok: $local_copy ($listed files verified)"
