#!/bin/bash
# Pull an immutable SQLite snapshot and the files necessary to use it.
# The host sees neither the age identity nor plaintext copies on the Mac.
set -euo pipefail
umask 077
export PATH=/usr/bin:/bin:/usr/sbin:/sbin
base="$HOME/Library/Application Support/VPanelBackup"
cd "$base"
ssh_cmd=(ssh -o BatchMode=yes -o ConnectTimeout=20 -o ServerAliveInterval=20 -o ServerAliveCountMax=3 1panel)
remote=/var/lib/docker/volumes/v-panel-data/_data/backups
stamp=$(date -u +%Y%m%dT%H%M%SZ)
if [ "$#" = 0 ]; then
  src=$("${ssh_cmd[@]}" "cd '$remote' && find . -maxdepth 1 -type f -name 'vpanel_db_????????_??????.db.verified' -mtime -2 -printf '%f\\n' | LC_ALL=C sort | tail -1")
  src=${src%.verified}
  [[ "$src" =~ ^vpanel_db_[0-9]{8}_[0-9]{6}\.db$ ]] || { echo "$stamp missing current snapshot" >&2; exit 1; }
  dest="archives/$src.tar.gz.age"
  if [ -s "$dest" ]; then exit 0; fi
else
  # One-shot verified release checkpoints only. Never pull a mutable database.
  [[ "$1" =~ ^/root/vpanel-codex-backups/[a-zA-Z0-9-]+/(pre|post)\.db$ ]] || exit 2
  remote=$(dirname "$1")
  src=$(basename "$1")
  dest="archives/checkpoint-$stamp-$src.tar.gz.age"
fi
part=$(mktemp "$base/archives/.incoming.XXXXXXXX")
trap 'rm -f "$part" "$part.list"' EXIT
echo "$stamp pull $src"
"${ssh_cmd[@]}" "set -euo pipefail
test -s '$remote/$src'
test ! -L '$remote/$src'
cd /var/lib/docker/volumes/v-panel-data/_data
extra=()
if [ -d panel-certs ]; then extra+=(panel-certs);fi
nice -n 15 tar -cf - -C '$remote' '$src' -C /var/lib/docker/volumes v-panel-config/_data v-panel-acme/_data -C /var/lib/docker/volumes/v-panel-data/_data certificates \"\${extra[@]}\" -C /root/Vpanel/deployments/docker certs .env docker-compose.yml docker-compose.override.yml | nice -n 15 gzip -1" |
  bin/age -R recipient.txt > "$part"
bin/age -d -i identity.txt "$part" | gzip -dc | tar -tf - >"$part.list"
grep -Fxq "$src" "$part.list"
grep -Fxq 'v-panel-config/_data/config.yaml' "$part.list"
grep -Fxq .env "$part.list"
mv "$part" "$dest"
echo "$(date -u +%Y%m%dT%H%M%SZ) verified $dest"
# Age out only our own automatic snapshots, after a successful verification.
find archives -type f -name 'vpanel_db_????????_??????.db.tar.gz.age' -mtime +13 -delete
