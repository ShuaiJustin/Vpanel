#!/bin/bash
# Run in the repository on the panel host after setting up /etc/vpanel-routes.json.
set -eu
cd "$(dirname "$0")/../../.."
test -s /etc/vpanel-routes.json
test -x /usr/local/bin/mihomo
install -d -m 0755 /usr/local/lib/vpanel
go build -o /usr/local/lib/vpanel/route-sync ./cmd/route-sync
install -m 0755 scripts/deploy/routes/monitor.py /usr/local/lib/vpanel/
install -m 0644 scripts/deploy/routes/vpanel-routes.{timer,service} /etc/systemd/system/
systemctl daemon-reload
systemctl enable --now vpanel-routes.timer
