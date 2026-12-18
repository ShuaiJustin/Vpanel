#!/usr/bin/env bash
set -euo pipefail

if [ "$EUID" -ne 0 ]; then
    echo "Run this test as root to exercise the manager's normal entry points."
    exit 1
fi

manager="$(dirname "$(realpath "$0")")/../public/downloads/mihomo-manager.sh"
test_dir="$(mktemp -d)"
trap 'rm -rf -- "$test_dir"' EXIT
export INSTALL_DIR="$test_dir/install" CONFIG_DIR="$test_dir/config" SERVICE_NAME=mihomo-test
export SYSTEMD_UNIT_DIR="$test_dir/units" MANAGER_STATE_DIR="$test_dir/state"
export SYSTEM_PROXY_FILE="$test_dir/profile.sh" BINARY_NAME=mihomo
export MIHOMO_TEST_DIR="$test_dir" PATH="$test_dir/bin:$PATH"
unset SUBSCRIPTION_URL
mkdir -p "$INSTALL_DIR" "$CONFIG_DIR/ui" "$SYSTEMD_UNIT_DIR" "$test_dir/bin"

cat > "$test_dir/bin/install" <<'EOF'
#!/usr/bin/env bash
if [[ "${@: -1}" == "$INSTALL_DIR/"* ]]; then
    echo "Operation not permitted" >&2
    exit 1
fi
exec /usr/bin/install "$@"
EOF

cat > "$test_dir/bin/systemctl" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$MIHOMO_TEST_DIR/systemctl.log"
case "${1:-}" in
    is-active) [[ "${@: -1}" = "$SERVICE_NAME-subscription-update.timer" ]] ;;
    show) echo 'ActiveState=activating' ;;
esac
EOF

cat > "$test_dir/bin/curl" <<'EOF'
#!/usr/bin/env bash
while [ "$#" -gt 0 ]; do
    case "$1" in
        --url) url="$2"; shift ;;
        -o) output="$2"; shift ;;
        --proto-redir) redirect_protocol="$2"; shift ;;
    esac
    shift
done
case "$url" in
    'https://example.invalid/saved')
        touch "$MIHOMO_TEST_DIR/downloading"
        for ((attempt = 0; attempt < 100; attempt++)); do
            if [ -e "$MIHOMO_TEST_DIR/release-download" ]; then
                cp "$MIHOMO_TEST_DIR/subscription.yaml" "$output"
                exit
            fi
            sleep 0.05
        done
        exit 1 ;;
    'https://example.invalid/sub?tokens[]=new&format=clashmeta')
        cp "$MIHOMO_TEST_DIR/subscription.yaml" "$output" ;;
    'https://example.invalid/manager.sh')
        [ "$redirect_protocol" = '=https' ] && cp "$MIHOMO_TEST_DIR/remote.sh" "$output" ;;
    *) exit 22 ;;
esac
EOF

printf '#!/bin/sh\nexit 0\n' > "$INSTALL_DIR/mihomo"
chmod +x "$test_dir/bin/"* "$INSTALL_DIR/mihomo"
printf 'fixture\n' > "$CONFIG_DIR/ui/index.html"
printf 'fixture\n' > "$CONFIG_DIR/Country.mmdb"
printf 'mode: rule\n' > "$test_dir/subscription.yaml"
run() { bash "$manager" "$@" > "$test_dir/output" 2>&1 || { cat "$test_dir/output"; return 1; }; }
expect_failure() {
    if bash "$@" > "$test_dir/output" 2>&1; then
        echo "Unexpected success" >&2
        cat "$test_dir/output"
        exit 1
    fi
}

legacy_manager="$INSTALL_DIR/$SERVICE_NAME-manager.sh"
subscription_unit="$SYSTEMD_UNIT_DIR/$SERVICE_NAME-subscription-update"
script_unit="$SYSTEMD_UNIT_DIR/$SERVICE_NAME-manager-update"
managed="$MANAGER_STATE_DIR/mihomo-manager.sh"
printf 'legacy\n' > "$legacy_manager"
printf 'ExecStart=%s update\n' "$legacy_manager" > "$subscription_unit.service"
printf 'https://example.invalid/saved\r\n' > "$CONFIG_DIR/subscription.url"
run auto-update enable 1
grep -Fx "ExecStart=/bin/bash $managed update" "$subscription_unit.service"
grep -Fx 'OnUnitActiveSec=1h' "$subscription_unit.timer"
grep -Fx "stop $SERVICE_NAME-subscription-update.timer" "$test_dir/systemctl.log"
grep -Fx "start $SERVICE_NAME-subscription-update.service" "$test_dir/systemctl.log"
grep -Fx "restart $SERVICE_NAME-subscription-update.timer" "$test_dir/systemctl.log"
grep -Fx 'legacy' "$legacy_manager"

new_url='https://example.invalid/sub?tokens[]=new&format=clashmeta'
bash "$managed" update > "$test_dir/old-update.log" 2>&1 &
old_pid=$!
for ((attempt = 0; attempt < 100; attempt++)); do
    [ ! -e "$test_dir/downloading" ] || break
    sleep 0.05
done
[ -e "$test_dir/downloading" ]
run auto-update enable 2 "$new_url" &
new_pid=$!
sleep 0.2
kill -0 "$new_pid"
touch "$test_dir/release-download"
wait "$old_pid" || { cat "$test_dir/old-update.log"; exit 1; }
wait "$new_pid"
grep -Fx "$new_url" "$CONFIG_DIR/subscription.url" >/dev/null
[ "$(stat -c %a "$CONFIG_DIR/subscription.url")" = 600 ]
if grep -qF "$new_url" "$subscription_unit.service"; then
    echo "Subscription URL leaked into the service unit" >&2
    exit 1
fi
cp "$CONFIG_DIR/config.yaml" "$test_dir/current.yaml"
chmod 0600 "$CONFIG_DIR/config.yaml"
expect_failure "$manager" auto-update enable 1 'https://example.invalid/broken'
cmp "$CONFIG_DIR/config.yaml" "$test_dir/current.yaml"
grep -Fx "$new_url" "$CONFIG_DIR/subscription.url" >/dev/null
grep -Fx 'OnUnitActiveSec=2h' "$subscription_unit.timer"
printf 'mode: direct\n' > "$test_dir/subscription.yaml"
rm "$CONFIG_DIR/subscription.url"
mkdir "$CONFIG_DIR/subscription.url"
expect_failure "$manager" auto-update enable 1 "$new_url"
grep -q '订阅链接保存失败' "$test_dir/output"
cmp "$CONFIG_DIR/config.yaml" "$test_dir/current.yaml"
[ "$(stat -c %a "$CONFIG_DIR/config.yaml")" = 600 ]
grep -Fx 'OnUnitActiveSec=2h' "$subscription_unit.timer"
rmdir "$CONFIG_DIR/subscription.url"
printf '%s\n' "$new_url" | bash "$manager" update
grep -Fx "$new_url" "$CONFIG_DIR/subscription.url" >/dev/null

expect_failure "$manager" script-auto-update enable http://example.invalid/manager.sh
ln -s "$test_dir/bin" "$test_dir/redirected"
MANAGER_STATE_DIR="$test_dir/redirected" expect_failure "$manager" script-auto-update enable
mkdir "$test_dir/untrusted"
chmod 0777 "$test_dir/untrusted"
MANAGER_STATE_DIR="$test_dir/untrusted/state" expect_failure "$manager" script-auto-update enable
run script-auto-update enable
grep -Fx 'https://raw.githubusercontent.com/ShuaiJustin/Vpanel/main/web/public/downloads/mihomo-manager.sh' "$MANAGER_STATE_DIR/update.url"
run script-auto-update enable https://example.invalid/manager.sh
grep -Fx 'OnUnitActiveSec=24h' "$script_unit.timer"
[ "$(stat -c %a "$MANAGER_STATE_DIR" "$managed" "$MANAGER_STATE_DIR/update.url" | paste -sd ' ')" = '700 700 600' ]
SYSTEMD_UNIT_PATH="$SYSTEMD_UNIT_DIR:/usr/lib/systemd/system" \
    systemd-analyze verify "$subscription_unit.service" "$subscription_unit.timer" "$script_unit.service" "$script_unit.timer"

printf 'not a Bash script\n' > "$test_dir/remote.sh"
expect_failure "$managed" scheduled-self-update
cmp "$manager" "$managed"
sed -n '1p; /^# Mihomo CLI/p; s/^SCRIPT_VERSION=.*/SCRIPT_VERSION="${SCRIPT_VERSION:-2099.01.01}"/p' "$manager" > "$test_dir/remote.sh"
expect_failure "$managed" scheduled-self-update
grep -q '缺少自动更新入口' "$test_dir/output"
cmp "$manager" "$managed"
sed 's/^SCRIPT_VERSION=.*/SCRIPT_VERSION="${SCRIPT_VERSION:-2099.01.01}"/' "$manager" > "$test_dir/remote.sh"
bash "$managed" scheduled-self-update
cmp "$managed" "$test_dir/remote.sh"
cmp "$managed.bak" "$manager"
cp "$manager" "$test_dir/remote.sh"
bash "$managed" scheduled-self-update
grep -F '2099.01.01' "$managed" >/dev/null

run auto-update disable
[ ! -e "$subscription_unit.timer" ]
[ -e "$script_unit.timer" ]
[ -x "$managed" ]
run script-auto-update disable
[ ! -e "$script_unit.timer" ]
[ ! -e "$MANAGER_STATE_DIR/update.url" ]
[ -x "$managed" ]
echo "Mihomo subscription and manager auto-update checks passed"
