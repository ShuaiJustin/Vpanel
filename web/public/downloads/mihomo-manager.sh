#!/usr/bin/env bash

# Mihomo CLI management script.
# Usage:
#   sudo bash mihomo-manager.sh install
#   sudo bash mihomo-manager.sh update "your Clash Meta/Mihomo subscription url"
#   sudo bash mihomo-manager.sh status

set -euo pipefail

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
CONFIG_DIR="${CONFIG_DIR:-/etc/mihomo}"
SERVICE_NAME="${SERVICE_NAME:-mihomo}"
BINARY_NAME="${BINARY_NAME:-mihomo}"
SYSTEMD_UNIT_DIR="${SYSTEMD_UNIT_DIR:-/etc/systemd/system}"
GITHUB_REPO="${GITHUB_REPO:-MetaCubeX/mihomo}"
DEFAULT_VERSION="${DEFAULT_VERSION:-v1.19.29}"
GITHUB_PROXY_MODE="${GITHUB_PROXY_MODE:-cn}"
GITHUB_PROXY_LIST="${GITHUB_PROXY_LIST:-https://gh.llkk.cc/ https://ghfast.top/ https://gh-proxy.com/ https://gh.ddlc.top/ https://ghproxy.net/}"
GEODATA_MMDB_URLS="${GEODATA_MMDB_URLS:-https://testingcf.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/country.mmdb https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release/country.mmdb}"
DASHBOARD_URL="${DASHBOARD_URL:-https://github.com/MetaCubeX/metacubexd/archive/refs/heads/gh-pages.zip}"
SUBSCRIPTION_FILE="$CONFIG_DIR/subscription.url"
SCRIPT_UPDATE_URL_FILE="$CONFIG_DIR/script-update.url"
SCRIPT_UPDATE_URL="${SCRIPT_UPDATE_URL:-}"
DEFAULT_SCRIPT_UPDATE_URL="https://raw.githubusercontent.com/ShuaiJustin/Vpanel/main/web/public/downloads/mihomo-manager.sh"
BACKUP_DIR="$CONFIG_DIR/backups"
DASHBOARD_DIR="$CONFIG_DIR/ui"
DASHBOARD_SECRET_FILE="$CONFIG_DIR/dashboard.secret"
DASHBOARD_BIND="${DASHBOARD_BIND:-127.0.0.1}"
DASHBOARD_PORT="${DASHBOARD_PORT:-9090}"
SYSTEM_PROXY_FILE="${SYSTEM_PROXY_FILE:-/etc/profile.d/mihomo.sh}"
AUTO_UPDATE_SERVICE="${SERVICE_NAME}-subscription-update"
AUTO_UPDATE_TIMER="${AUTO_UPDATE_SERVICE}.timer"
MANAGER_STATE_DIR="${MANAGER_STATE_DIR:-/var/lib/${SERVICE_NAME}-manager}"
AUTO_UPDATE_SCRIPT="$MANAGER_STATE_DIR/mihomo-manager.sh"
SCRIPT_AUTO_UPDATE_URL_FILE="$MANAGER_STATE_DIR/update.url"
SCRIPT_AUTO_UPDATE_SERVICE="${SERVICE_NAME}-manager-update"

CURL_CONNECT_TIMEOUT="${CURL_CONNECT_TIMEOUT:-8}"
CURL_METADATA_MAX_TIME="${CURL_METADATA_MAX_TIME:-20}"
CURL_MAX_TIME="${CURL_MAX_TIME:-300}"
CURL_RETRY="${CURL_RETRY:-3}"
CURL_LOW_SPEED_LIMIT="${CURL_LOW_SPEED_LIMIT:-10240}"
CURL_LOW_SPEED_TIME="${CURL_LOW_SPEED_TIME:-20}"
SUBSCRIPTION_USER_AGENT="${SUBSCRIPTION_USER_AGENT:-Clash.Meta}"
SUBSCRIPTION_CONNECT_TIMEOUT="${SUBSCRIPTION_CONNECT_TIMEOUT:-8}"
SUBSCRIPTION_MAX_TIME="${SUBSCRIPTION_MAX_TIME:-120}"
SUBSCRIPTION_RETRY="${SUBSCRIPTION_RETRY:-1}"
CONFIG_TEST_TIMEOUT="${CONFIG_TEST_TIMEOUT:-30}"
VERIFY_CONNECT_TIMEOUT="${VERIFY_CONNECT_TIMEOUT:-8}"
VERIFY_MAX_TIME="${VERIFY_MAX_TIME:-20}"
VERIFY_URLS="${VERIFY_URLS:-https://www.google.com/generate_204 https://www.gstatic.com/generate_204 https://cp.cloudflare.com/generate_204}"
SCRIPT_VERSION="${SCRIPT_VERSION:-2026.12.17}"

print_info() { echo -e "${BLUE}[INFO]${NC} $*"; }
print_success() { echo -e "${GREEN}[SUCCESS]${NC} $*"; }
print_warning() { echo -e "${YELLOW}[WARNING]${NC} $*"; }
print_error() { echo -e "${RED}[ERROR]${NC} $*"; }

check_root() {
    if [ "${EUID:-$(id -u)}" -ne 0 ]; then
        print_error "此操作需要 root 权限"
        exit 1
    fi
}

require_commands() {
    local cmd missing=0
    for cmd in "$@"; do
        if ! command -v "$cmd" >/dev/null 2>&1; then
            print_error "缺少必要命令: $cmd"
            missing=1
        fi
    done
    [ "$missing" -eq 0 ] || exit 1
}

append_systemd_environment() {
    local unit_file="$1"
    local name="$2"
    local value="$3"

    case "$value" in
        *$'\n'*|*$'\r'*)
            print_error "systemd 环境变量 $name 不能包含换行符"
            return 1
            ;;
    esac
    value=${value//\\/\\\\}
    value=${value//\"/\\\"}
    value=${value//\%/%%}
    printf 'Environment="%s=%s"\n' "$name" "$value" >> "$unit_file"
}

install_package_if_possible() {
    local package_name="$1"

    if command -v apt-get >/dev/null 2>&1; then
        apt-get update
        DEBIAN_FRONTEND=noninteractive apt-get install -y "$package_name"
        return
    fi

    if command -v dnf >/dev/null 2>&1; then
        dnf install -y "$package_name"
        return
    fi

    if command -v yum >/dev/null 2>&1; then
        yum install -y "$package_name"
        return
    fi

    if command -v apk >/dev/null 2>&1; then
        apk add --no-cache "$package_name"
        return
    fi

    return 1
}

ensure_unzip() {
    if command -v unzip >/dev/null 2>&1; then
        return 0
    fi

    print_warning "未找到 unzip，尝试自动安装..."
    install_package_if_possible unzip || return 1
}

check_systemd() {
    require_commands systemctl
    if ! systemctl >/dev/null 2>&1; then
        print_error "当前环境无法使用 systemd/systemctl"
        print_info "如是容器、OpenVZ 或很老的系统，请手动运行 mihomo 或改用其他 init 脚本"
        exit 1
    fi
}

check_installed() {
    if [ ! -x "$INSTALL_DIR/$BINARY_NAME" ]; then
        print_error "Mihomo 未安装"
        print_info "请先运行: $0 install"
        exit 1
    fi
}

detect_arch() {
    local arch
    arch=$(uname -m)
    DEFAULT_MIHOMO_VARIANT=""
    case "$arch" in
        x86_64)
            ARCH="amd64"
            DEFAULT_MIHOMO_VARIANT="compatible"
            ;;
        i386|i486|i586|i686) ARCH="386" ;;
        aarch64|arm64) ARCH="arm64" ;;
        armv7l) ARCH="armv7" ;;
        *)
            print_error "不支持的系统架构: $arch"
            exit 1
            ;;
    esac
}

curl_without_proxy() {
    env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY \
        -u all_proxy -u ALL_PROXY curl "$@"
}

github_download_urls() {
    local url="$1"
    local proxy="${CLASH_META_GITHUB_PROXY:-${GITHUB_PROXY:-}}"
    local item
    local seen=" "

    if [ -n "$proxy" ]; then
        echo "${proxy%/}/$url"
        return
    fi

    if [ "$GITHUB_PROXY_MODE" != "direct" ]; then
        for item in $GITHUB_PROXY_LIST; do
            [ -n "$item" ] || continue
            case "$seen" in
                *" $item "*) continue ;;
            esac
            seen="${seen}${item} "
            echo "${item%/}/$url"
        done
    fi

    if [ "$GITHUB_PROXY_MODE" != "proxy" ]; then
        echo "$url"
    fi

    if [ "$GITHUB_PROXY_MODE" = "direct" ]; then
        for item in $GITHUB_PROXY_LIST; do
            [ -n "$item" ] || continue
            case "$seen" in
                *" $item "*) continue ;;
            esac
            seen="${seen}${item} "
            echo "${item%/}/$url"
        done
    fi
}

curl_get_text() {
    local url="$1"
    curl -fsSL --connect-timeout "$CURL_CONNECT_TIMEOUT" --max-time "$CURL_METADATA_MAX_TIME" "$url" 2>/dev/null \
        || curl_without_proxy -fsSL --connect-timeout "$CURL_CONNECT_TIMEOUT" --max-time "$CURL_METADATA_MAX_TIME" "$url" 2>/dev/null
}

curl_download_file() {
    local url="$1"
    local output="$2"

    print_info "尝试下载: $url"
    if curl -fL --retry "$CURL_RETRY" --retry-delay 2 --progress-bar \
        --connect-timeout "$CURL_CONNECT_TIMEOUT" --max-time "$CURL_MAX_TIME" \
        --speed-limit "$CURL_LOW_SPEED_LIMIT" --speed-time "$CURL_LOW_SPEED_TIME" \
        -o "$output" "$url"; then
        return 0
    fi

    print_warning "当前网络或环境代理下载失败，自动绕过代理重试..."
    curl_without_proxy -fL --retry "$CURL_RETRY" --retry-delay 2 --progress-bar \
        --connect-timeout "$CURL_CONNECT_TIMEOUT" --max-time "$CURL_MAX_TIME" \
        --speed-limit "$CURL_LOW_SPEED_LIMIT" --speed-time "$CURL_LOW_SPEED_TIME" \
        -o "$output" "$url"
}

normalize_version() {
    if [ -n "${LATEST_VERSION:-}" ] && [[ "$LATEST_VERSION" != v* ]]; then
        LATEST_VERSION="v$LATEST_VERSION"
    fi
}

get_latest_version() {
    local url

    if [ -n "${MIHOMO_VERSION:-}" ]; then
        LATEST_VERSION="$MIHOMO_VERSION"
        normalize_version
        print_info "使用指定版本: $LATEST_VERSION"
        return
    fi

    print_info "获取 Mihomo 最新版本..."
    LATEST_VERSION=""
    for url in $(github_download_urls "https://api.github.com/repos/${GITHUB_REPO}/releases/latest"); do
        LATEST_VERSION=$(curl_get_text "$url" | grep '"tag_name"' | sed -E 's/.*"([^"]+)".*/\1/' || true)
        [ -n "$LATEST_VERSION" ] && break
    done

    if [ -z "$LATEST_VERSION" ]; then
        print_warning "GitHub API 访问失败，尝试解析 Releases 页面..."
        for url in $(github_download_urls "https://github.com/${GITHUB_REPO}/releases/latest"); do
            LATEST_VERSION=$(curl_get_text "$url" | grep -oE 'tag/v[0-9][^"]+' | sed 's#tag/##' | head -1 || true)
            [ -n "$LATEST_VERSION" ] && break
        done
    fi

    if [ -z "$LATEST_VERSION" ]; then
        LATEST_VERSION="$DEFAULT_VERSION"
        print_warning "无法自动获取版本，使用默认版本: $LATEST_VERSION"
    else
        normalize_version
        print_success "最新版本: $LATEST_VERSION"
    fi
}

detect_mihomo_variant() {
    if [ -n "${MIHOMO_VARIANT:-}" ]; then
        MIHOMO_VARIANT="${MIHOMO_VARIANT#-}"
        print_info "使用指定构建变体: $MIHOMO_VARIANT"
        return
    fi

    MIHOMO_VARIANT="${DEFAULT_MIHOMO_VARIANT:-}"
    if [ -n "$MIHOMO_VARIANT" ]; then
        print_info "使用兼容构建，适合老旧 AMD64 CPU"
    fi
}

build_asset_name() {
    local variant_part=""
    detect_mihomo_variant
    if [ -n "${MIHOMO_VARIANT:-}" ]; then
        variant_part="-${MIHOMO_VARIANT}"
    fi
    ASSET_NAME="mihomo-linux-${ARCH}${variant_part}-${LATEST_VERSION}.gz"
}

check_binary_runtime() {
    local binary_file="${1:-$INSTALL_DIR/$BINARY_NAME}"
    local output

    output=$("$binary_file" -v 2>&1) || {
        print_error "mihomo 二进制无法在当前机器运行"
        echo "$output"
        if echo "$output" | grep -qi "microarchitecture"; then
            print_info "这是 CPU 指令集不兼容。老旧 AMD64 CPU 应使用 compatible 或 v1 构建。"
        fi
        return 1
    }

    print_info "二进制版本: $(echo "$output" | head -1)"
}

create_sample_config() {
    mkdir -p "$CONFIG_DIR"
    local secret
    secret=$(ensure_dashboard_secret)
    cat > "$CONFIG_DIR/config.yaml" <<EOF
mixed-port: 7890
port: 7891
socks-port: 7892
# HTTP/SOCKS proxies and DNS resolver bind to localhost only by default
# so this machine doesn't become an open proxy / DNS amplifier for the LAN.
# Set allow-lan: true and bind-address: '*' if you want LAN devices to use
# this box as their proxy.
allow-lan: false
bind-address: '127.0.0.1'
mode: rule
log-level: info
ipv6: true
# Dashboard binds to ${DASHBOARD_BIND} only for safety. To reach it from
# outside the box, use an SSH tunnel:
#   ssh -L 9090:127.0.0.1:${DASHBOARD_PORT} user@server
# Then open http://127.0.0.1:${DASHBOARD_PORT}/ui locally.
external-controller: ${DASHBOARD_BIND}:${DASHBOARD_PORT}
external-ui: ui
external-ui-url: https://github.com/MetaCubeX/metacubexd/archive/refs/heads/gh-pages.zip
secret: "${secret}"
unified-delay: true
tcp-concurrent: true

dns:
  enable: true
  # Localhost only by default; expose to LAN by changing this to 0.0.0.0:1053
  # ONLY if other devices on a trusted network need this box as their resolver.
  listen: 127.0.0.1:1053
  ipv6: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver:
    - 223.5.5.5
    - 119.29.29.29
  fallback:
    - 8.8.8.8
    - 1.1.1.1

tun:
  enable: false
  stack: system
  dns-hijack:
    - any:53
  auto-route: true
  auto-detect-interface: true

proxies: []

proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - DIRECT

rules:
  - MATCH,DIRECT
EOF
    chmod 0644 "$CONFIG_DIR/config.yaml"
    print_success "示例配置已创建: $CONFIG_DIR/config.yaml"
    print_info "Dashboard 监听 ${DASHBOARD_BIND}:${DASHBOARD_PORT}（默认仅本机访问），secret 写入 $DASHBOARD_SECRET_FILE"
    print_info "HTTP/SOCKS/DNS 入口默认仅 127.0.0.1。如需让局域网设备使用，请改 allow-lan/bind-address/dns.listen"
}

# ensure_dashboard_secret returns (and persists on first call) a random
# secret used by Mihomo's external-controller. Stored at $DASHBOARD_SECRET_FILE
# with 600 perms so only root reads it. Idempotent: subsequent calls return
# the same value so the dashboard's saved password stays valid across
# subscription updates.
ensure_dashboard_secret() {
    if [ -s "$DASHBOARD_SECRET_FILE" ]; then
        cat "$DASHBOARD_SECRET_FILE"
        return
    fi
    mkdir -p "$CONFIG_DIR"
    local s
    if command -v openssl >/dev/null 2>&1; then
        s=$(openssl rand -hex 16)
    elif [ -r /dev/urandom ]; then
        s=$(head -c 32 /dev/urandom | base64 | tr -d '/+=\n' | head -c 24)
    else
        s="vpanel-$(date +%s)"
    fi
    local old_umask
    old_umask=$(umask)
    umask 077
    printf '%s\n' "$s" > "$DASHBOARD_SECRET_FILE"
    umask "$old_umask"
    chmod 600 "$DASHBOARD_SECRET_FILE" 2>/dev/null || true
    printf '%s' "$s"
}

ensure_dashboard_config() {
    local config_file="${1:-$CONFIG_DIR/config.yaml}"

    [ -f "$config_file" ] || return 0

    if ! grep -q '^external-controller:' "$config_file"; then
        # Bind to localhost only by default. Subscriptions that ship their
        # own external-controller (e.g. with 0.0.0.0) are left alone, on the
        # assumption that the subscription author meant it. Set
        # DASHBOARD_BIND=0.0.0.0 in env to opt back into LAN exposure.
        printf '\nexternal-controller: %s:%s\n' "$DASHBOARD_BIND" "$DASHBOARD_PORT" >> "$config_file"
    fi

    if ! grep -q '^external-ui:' "$config_file"; then
        printf 'external-ui: ui\n' >> "$config_file"
    fi

    if ! grep -q '^external-ui-url:' "$config_file"; then
        printf 'external-ui-url: %s\n' "$DASHBOARD_URL" >> "$config_file"
    fi

    if ! grep -q '^secret:' "$config_file"; then
        local secret
        secret=$(ensure_dashboard_secret)
        printf 'secret: "%s"\n' "$secret" >> "$config_file"
        print_info "Dashboard secret 已写入 $config_file（值见 $DASHBOARD_SECRET_FILE）"
    fi
}

create_systemd_service() {
    check_systemd
    cat > "$SYSTEMD_UNIT_DIR/${SERVICE_NAME}.service" <<EOF
[Unit]
Description=Mihomo Service
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=root
WorkingDirectory=$CONFIG_DIR
ExecStartPre=$INSTALL_DIR/$BINARY_NAME -t -d $CONFIG_DIR -f $CONFIG_DIR/config.yaml
ExecStart=$INSTALL_DIR/$BINARY_NAME -d $CONFIG_DIR -f $CONFIG_DIR/config.yaml
Restart=on-failure
RestartSec=5s
TimeoutStartSec=45s
LimitNOFILE=1048576

# Sandboxing — keep mihomo's blast radius small if a vulnerability lets an
# attacker execute code inside the daemon. Capabilities cover the TUN
# device + binding to <1024 ports; everything else is restricted.
NoNewPrivileges=true
ProtectSystem=full
ProtectHome=read-only
PrivateTmp=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
ReadWritePaths=$CONFIG_DIR
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_NET_RAW
CapabilityBoundingSet=CAP_NET_ADMIN CAP_NET_BIND_SERVICE CAP_NET_RAW
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK
RestrictNamespaces=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=true
SystemCallArchitectures=native

[Install]
WantedBy=multi-user.target
EOF
    systemctl daemon-reload
    print_success "systemd 服务已创建"
}

get_yaml_scalar() {
    local key="$1"
    local file="${2:-$CONFIG_DIR/config.yaml}"
    [ -f "$file" ] || return 0
    awk -v key="$key" '
        {
            if ($0 ~ /^[[:space:]]/) next
            line=$0
            split(line, parts, ":")
            name=parts[1]
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", name)
        }
        name == key {
            value=line
            sub(/^[^:]*:/, "", value)
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", value)
            gsub(/^["'\''"]|["'\''"]$/, "", value)
            print value
            exit
        }
    ' "$file"
}

is_valid_tcp_port() {
    local port="$1"
    [[ "$port" =~ ^[0-9]{1,5}$ ]] && ((10#$port >= 1 && 10#$port <= 65535))
}

get_http_proxy_port() {
    local mixed_port http_port
    mixed_port=$(get_yaml_scalar "mixed-port")
    http_port=$(get_yaml_scalar "port")
    if [ -n "$mixed_port" ]; then
        is_valid_tcp_port "$mixed_port" || {
            print_error "mixed-port 不是有效端口: $mixed_port" >&2
            return 1
        }
        echo "$mixed_port"
    elif [ -n "$http_port" ]; then
        is_valid_tcp_port "$http_port" || {
            print_error "port 不是有效端口: $http_port" >&2
            return 1
        }
        echo "$http_port"
    else
        echo "7890"
    fi
}

get_socks_proxy_port() {
    local mixed_port socks_port
    mixed_port=$(get_yaml_scalar "mixed-port")
    socks_port=$(get_yaml_scalar "socks-port")
    if [ -n "$mixed_port" ]; then
        is_valid_tcp_port "$mixed_port" || return 1
        echo "$mixed_port"
    elif [ -n "$socks_port" ]; then
        is_valid_tcp_port "$socks_port" || {
            print_error "socks-port 不是有效端口: $socks_port" >&2
            return 1
        }
        echo "$socks_port"
    fi
}

configure_system_proxy() {
    local http_port socks_port all_proxy

    if [ -e "$SYSTEM_PROXY_FILE" ] && ! grep -q '^# Mihomo 代理配置$' "$SYSTEM_PROXY_FILE"; then
        print_error "目标文件已存在且不是本脚本生成，拒绝覆盖: $SYSTEM_PROXY_FILE"
        return 1
    fi

    http_port=$(get_http_proxy_port) || return 1
    socks_port=$(get_socks_proxy_port) || return 1
    if [ -n "$socks_port" ] && [ "$socks_port" != "$http_port" ] && ! is_tcp_port_open 127.0.0.1 "$socks_port"; then
        print_warning "独立 SOCKS 端口未监听，all_proxy 将使用 HTTP 代理: 127.0.0.1:$http_port"
        socks_port=""
    fi
    if [ -n "$socks_port" ]; then
        all_proxy="socks5h://127.0.0.1:$socks_port"
    else
        all_proxy="http://127.0.0.1:$http_port"
        print_warning "未配置独立 SOCKS 端口，all_proxy 将回退到 HTTP 代理"
    fi
    cat > "$SYSTEM_PROXY_FILE" <<EOF
# Mihomo 代理配置
export http_proxy=http://127.0.0.1:$http_port
export https_proxy=http://127.0.0.1:$http_port
export all_proxy=$all_proxy
export no_proxy=localhost,127.0.0.1,::1
export HTTP_PROXY=\$http_proxy
export HTTPS_PROXY=\$https_proxy
export ALL_PROXY=\$all_proxy
export NO_PROXY=\$no_proxy
EOF
    chmod 0644 "$SYSTEM_PROXY_FILE"
    rm -f "${SYSTEM_PROXY_FILE}.disabled"
    print_success "登录终端代理已写入: $SYSTEM_PROXY_FILE"
}

enable_system_proxy() {
    check_root
    check_installed
    check_systemd
    require_commands timeout

    local http_port
    http_port=$(get_http_proxy_port) || return 1
    if ! systemctl is-active --quiet "$SERVICE_NAME"; then
        print_error "Mihomo 服务未运行，拒绝启用登录终端代理"
        print_info "请先执行: $0 start"
        return 1
    fi
    if ! is_tcp_port_open 127.0.0.1 "$http_port"; then
        print_error "本机 HTTP 代理端口未监听: 127.0.0.1:$http_port"
        return 1
    fi
    configure_system_proxy
    print_info "新登录终端后生效；脚本无法修改当前父终端"
    print_info "当前终端启用请执行: source $SYSTEM_PROXY_FILE"
}

disable_system_proxy_file() {
    check_root
    if [ -f "$SYSTEM_PROXY_FILE" ]; then
        if ! grep -q '^# Mihomo 代理配置$' "$SYSTEM_PROXY_FILE"; then
            print_error "目标文件不是本脚本生成，拒绝删除: $SYSTEM_PROXY_FILE"
            return 1
        fi
        rm -f "$SYSTEM_PROXY_FILE" "${SYSTEM_PROXY_FILE}.disabled"
        print_success "登录终端代理已停用"
    else
        print_info "登录终端代理未启用"
    fi
    print_info "已打开的终端需执行: unset http_proxy https_proxy all_proxy no_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY"
}

ensure_country_mmdb() {
    local mmdb_file="$CONFIG_DIR/Country.mmdb"
    local temp_file url
    [ -s "$mmdb_file" ] && return 0
    command -v curl >/dev/null 2>&1 || return 0
    command -v mktemp >/dev/null 2>&1 || return 0

    mkdir -p "$CONFIG_DIR"
    temp_file=$(mktemp "$CONFIG_DIR/Country.mmdb.download.XXXXXX")
    print_info "下载 Country.mmdb，避免首次启动时卡在 geodata 下载..."

    for url in $GEODATA_MMDB_URLS $(github_download_urls "https://github.com/MetaCubeX/meta-rules-dat/releases/download/latest/country.mmdb"); do
        rm -f "$temp_file"
        if curl_download_file "$url" "$temp_file" && [ -s "$temp_file" ]; then
            mv -f "$temp_file" "$mmdb_file"
            chmod 0644 "$mmdb_file"
            print_success "Country.mmdb 已准备好"
            return 0
        fi
        print_warning "Country.mmdb 下载失败，尝试下一个地址..."
    done

    rm -f "$temp_file"
    print_warning "Country.mmdb 预下载失败，首次启动可能会等待 mihomo 自动下载"
}

ensure_dashboard_ui() {
    local temp_file
    local temp_dir
    local index_file
    local source_dir
    local url

    if [ -s "$DASHBOARD_DIR/index.html" ]; then
        return 0
    fi

    command -v curl >/dev/null 2>&1 || {
        print_warning "缺少 curl，跳过 MetaCubeXD 面板预下载"
        return 0
    }

    command -v mktemp >/dev/null 2>&1 || {
        print_warning "缺少 mktemp，跳过 MetaCubeXD 面板预下载"
        return 0
    }

    if ! ensure_unzip; then
        print_warning "缺少 unzip，跳过 MetaCubeXD 面板预下载；mihomo 可能会按 external-ui-url 自动下载"
        return 0
    fi

    mkdir -p "$CONFIG_DIR"
    temp_file=$(mktemp "$CONFIG_DIR/metacubexd.XXXXXX.zip")
    temp_dir=$(mktemp -d "$CONFIG_DIR/metacubexd.XXXXXX")

    print_info "下载 MetaCubeXD 面板资源，确保 http://服务器IP:9090/ui 可用..."
    for url in $(github_download_urls "$DASHBOARD_URL"); do
        rm -f "$temp_file"
        if curl_download_file "$url" "$temp_file" && [ -s "$temp_file" ]; then
            rm -rf "$temp_dir"/*
            if unzip -oq "$temp_file" -d "$temp_dir"; then
                index_file=$(find "$temp_dir" -name index.html -type f | head -1 || true)
                if [ -n "$index_file" ]; then
                    source_dir=$(dirname "$index_file")
                    rm -rf "$DASHBOARD_DIR"
                    mkdir -p "$DASHBOARD_DIR"
                    cp -R "$source_dir"/. "$DASHBOARD_DIR"/
                    chmod -R u=rwX,go=rX "$DASHBOARD_DIR"
                    rm -rf "$temp_dir" "$temp_file"
                    print_success "MetaCubeXD 面板资源已准备好: $DASHBOARD_DIR"
                    return 0
                fi
            fi
        fi
        print_warning "MetaCubeXD 面板下载失败，尝试下一个地址..."
    done

    rm -rf "$temp_dir" "$temp_file"
    print_warning "MetaCubeXD 面板预下载失败；可稍后执行: $0 dashboard"
}

count_config_section_items() {
    local config_file="$1"
    local section="$2"
    local pattern="$3"
    awk -v target="$section" -v item_pattern="$pattern" '
        /^[^[:space:]#][^:]*:/ {
            current=$1
            sub(":$", "", current)
        }
        current == target && $0 ~ item_pattern {
            count++
        }
        END { print count + 0 }
    ' "$config_file"
}

show_config_summary() {
    local config_file="${1:-$CONFIG_DIR/config.yaml}"
    local proxy_count provider_count group_count rule_count
    [ -f "$config_file" ] || return 0
    proxy_count=$(count_config_section_items "$config_file" "proxies" "^[[:space:]]*(-[[:space:]]+)?name:[[:space:]]|^[[:space:]]*-[[:space:]]*\{[^}]*name:")
    provider_count=$(count_config_section_items "$config_file" "proxy-providers" "^[[:space:]][[:space:]][^[:space:]#][^:]*:")
    group_count=$(count_config_section_items "$config_file" "proxy-groups" "^[[:space:]]*(-[[:space:]]+)?name:[[:space:]]|^[[:space:]]*-[[:space:]]*\{[^}]*name:")
    rule_count=$(count_config_section_items "$config_file" "rules" "^[[:space:]]*-")
    print_info "配置摘要: 代理节点 ${proxy_count} 个，代理提供器 ${provider_count} 个，代理组 ${group_count} 个，规则 ${rule_count} 条"
    if [ "$proxy_count" -eq 0 ] && [ "$provider_count" -eq 0 ]; then
        print_warning "当前配置没有代理节点或代理提供器，只能直连；请使用: $0 update '订阅链接'"
    fi
}

validate_config_file() {
    local config_file="$1"
    local output status
    [ -s "$config_file" ] || {
        print_error "配置文件为空"
        return 1
    }

    ensure_country_mmdb
    set +e
    if command -v timeout >/dev/null 2>&1; then
        output=$(timeout "$CONFIG_TEST_TIMEOUT" "$INSTALL_DIR/$BINARY_NAME" -t -d "$CONFIG_DIR" -f "$config_file" 2>&1)
        status=$?
    else
        output=$("$INSTALL_DIR/$BINARY_NAME" -t -d "$CONFIG_DIR" -f "$config_file" 2>&1)
        status=$?
    fi
    set -e

    if [ "$status" -ne 0 ]; then
        print_error "配置校验失败"
        echo "$output"
        [ "$status" -eq 124 ] && print_info "配置校验超时，可重试: CONFIG_TEST_TIMEOUT=60 $0 test"
        return 1
    fi

    print_success "配置校验通过"
}

install_mihomo() {
    check_root
    require_commands curl gunzip uname mktemp date install ln
    check_systemd

    detect_arch
    print_info "系统架构: $ARCH"
    get_latest_version
    build_asset_name

    local origin_download_url="https://github.com/${GITHUB_REPO}/releases/download/${LATEST_VERSION}/${ASSET_NAME}"
    local temp_file="/tmp/${ASSET_NAME}"
    local output_file="${temp_file%.gz}"
    local download_url downloaded=0

    print_info "目标文件: $ASSET_NAME"
    rm -f "$temp_file" "$output_file"

    if [ -n "${MIHOMO_DOWNLOAD_URL:-}" ]; then
        if curl_download_file "$MIHOMO_DOWNLOAD_URL" "$temp_file"; then
            downloaded=1
        fi
    else
        for download_url in $(github_download_urls "$origin_download_url"); do
            rm -f "$temp_file"
            if curl_download_file "$download_url" "$temp_file"; then
                downloaded=1
                break
            fi
            print_warning "这个下载地址失败，自动尝试下一个地址..."
        done
    fi

    if [ "$downloaded" -ne 1 ] || [ ! -s "$temp_file" ]; then
        print_error "下载失败"
        print_info "手动下载地址: $origin_download_url"
        print_info "也可指定: MIHOMO_DOWNLOAD_URL=https://...gz $0 install"
        exit 1
    fi

    print_info "解压并校验..."
    gunzip -f "$temp_file"
    chmod 0755 "$output_file"
    check_binary_runtime "$output_file" || {
        rm -f "$output_file"
        exit 1
    }
    install -m 755 "$output_file" "$INSTALL_DIR/$BINARY_NAME"
    rm -f "$output_file"
    ln -sf "$INSTALL_DIR/$BINARY_NAME" "$INSTALL_DIR/clash-meta"
    [ -f "$CONFIG_DIR/config.yaml" ] || create_sample_config
    ensure_dashboard_config "$CONFIG_DIR/config.yaml"
    ensure_country_mmdb
    ensure_dashboard_ui
    create_systemd_service
    print_info "安装不会修改登录终端代理；需要时请在服务启动后执行: $0 proxy on"

    print_success "Mihomo 安装完成"
    show_usage
}

start_service() {
    check_root
    check_installed
    check_systemd
    systemctl start "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        print_success "服务已启动"
        systemctl status "$SERVICE_NAME" --no-pager || true
    else
        print_error "服务启动失败"
        systemctl status "$SERVICE_NAME" --no-pager || true
        exit 1
    fi
}

stop_service() {
    check_root
    check_installed
    check_systemd
    systemctl stop "$SERVICE_NAME"
    print_success "服务已停止"
}

restart_service() {
    check_root
    check_installed
    check_systemd
    systemctl restart "$SERVICE_NAME"
    sleep 1
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        print_success "服务已重启"
    else
        print_error "服务重启失败"
        systemctl status "$SERVICE_NAME" --no-pager || true
        exit 1
    fi
}

enable_service() {
    check_root
    check_installed
    check_systemd
    systemctl enable "$SERVICE_NAME"
    print_success "已启用开机自启"
}

disable_service() {
    check_root
    check_installed
    check_systemd
    systemctl disable "$SERVICE_NAME"
    print_success "已禁用开机自启"
}

show_status() {
    check_installed
    check_systemd
    echo "=========================================="
    echo "  Mihomo 状态"
    echo "=========================================="
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        print_success "服务状态: 运行中"
    else
        print_error "服务状态: 已停止"
    fi
    if systemctl is-enabled --quiet "$SERVICE_NAME" 2>/dev/null; then
        print_info "开机自启: 已启用"
    else
        print_info "开机自启: 未启用"
    fi
    if systemctl is-enabled --quiet "$AUTO_UPDATE_TIMER" 2>/dev/null; then
        print_info "订阅自动更新: 已启用"
    else
        print_info "订阅自动更新: 未启用"
    fi
    show_update_status "$SCRIPT_AUTO_UPDATE_SERVICE" "管理脚本自动更新"
    print_info "版本: $("$INSTALL_DIR/$BINARY_NAME" -v 2>&1 | head -1)"
    print_info "配置文件: $CONFIG_DIR/config.yaml"
    if [ -s "$DASHBOARD_SECRET_FILE" ]; then
        print_info "Dashboard URL: http://${DASHBOARD_BIND}:${DASHBOARD_PORT}/ui"
        print_info "Dashboard secret 文件: $DASHBOARD_SECRET_FILE （仅 root 可读）"
        if [ "$DASHBOARD_BIND" = "127.0.0.1" ]; then
            print_info "Dashboard 仅本机访问，远程访问请用 SSH 隧道: ssh -L ${DASHBOARD_PORT}:127.0.0.1:${DASHBOARD_PORT} user@host"
        fi
    fi
    show_config_summary "$CONFIG_DIR/config.yaml"
    systemctl status "$SERVICE_NAME" --no-pager || true
}

show_logs() {
    check_installed
    check_systemd
    print_info "查看 Mihomo 日志，Ctrl+C 退出"
    journalctl -u "$SERVICE_NAME" -f
}

get_subscription_url() {
    local input_url="${1:-}"
    if [ -z "$input_url" ] && [ -n "${SUBSCRIPTION_URL:-}" ]; then
        input_url="$SUBSCRIPTION_URL"
    fi
    if [ -z "$input_url" ] && [ -s "$SUBSCRIPTION_FILE" ]; then
        IFS= read -r input_url < "$SUBSCRIPTION_FILE" || true
        input_url=${input_url%$'\r'}
        print_info "使用已保存订阅链接"
    fi
    if [ -z "$input_url" ]; then
        IFS= read -rs -p "请输入订阅链接: " input_url || true
        if [ -t 0 ]; then echo; fi
    fi
    validate_subscription_url "$input_url" || return 1
    SUBSCRIPTION_URL="$input_url"
}

validate_subscription_url() {
    if ! [[ "$1" =~ ^https?://[^/?#[:space:]]+[^[:space:]]*$ ]]; then
        print_error "请输入有效的 HTTP 或 HTTPS 订阅链接"
        return 1
    fi
}

write_private_value() (
    local target="$1" tmp_file
    tmp_file=$(mktemp "${target}.XXXXXX") || return 1
    trap 'rm -f -- "$tmp_file"' EXIT
    printf '%s\n' "$2" > "$tmp_file" && mv -fT -- "$tmp_file" "$target"
)

is_tcp_port_open() {
    local host="$1"
    local port="$2"
    is_valid_tcp_port "$port" || return 1
    timeout 1 bash -c 'exec 3<>"/dev/tcp/$1/$2"' bash "$host" "$port" >/dev/null 2>&1
}

subscription_proxy_urls() {
    local mixed_port http_port socks_port
    mixed_port=$(get_yaml_scalar "mixed-port")
    http_port=$(get_yaml_scalar "port")
    socks_port=$(get_yaml_scalar "socks-port")
    [ -n "$mixed_port" ] && is_valid_tcp_port "$mixed_port" && echo "http://127.0.0.1:$mixed_port"
    [ -n "$http_port" ] && is_valid_tcp_port "$http_port" && echo "http://127.0.0.1:$http_port"
    [ -n "$socks_port" ] && is_valid_tcp_port "$socks_port" && echo "socks5h://127.0.0.1:$socks_port"
    echo "http://127.0.0.1:7890"
    echo "socks5h://127.0.0.1:7892"
}

get_controller_base_url() {
    local controller host port

    controller=$(get_yaml_scalar "external-controller")
    controller="${controller:-127.0.0.1:9090}"
    controller="${controller#http://}"
    controller="${controller#https://}"

    case "$controller" in
        :*)
            host="127.0.0.1"
            port="${controller#:}"
            ;;
        *:*)
            host="${controller%:*}"
            port="${controller##*:}"
            ;;
        *)
            host="127.0.0.1"
            port="$controller"
            ;;
    esac

    case "$host" in
        ""|"*"|"0.0.0.0"|"::"|"[::]")
            host="127.0.0.1"
            ;;
    esac

    echo "http://$host:$port"
}

controller_api_request() {
    local method="$1"
    local path="$2"
    local secret
    local base_url

    base_url=$(get_controller_base_url)
    secret=$(get_yaml_scalar "secret")
    if [ -n "$secret" ]; then
        curl_without_proxy -fsS -X "$method" \
            --connect-timeout "$VERIFY_CONNECT_TIMEOUT" \
            --max-time "$VERIFY_MAX_TIME" \
            -H "Authorization: Bearer $secret" \
            "${@:3}" "$base_url$path"
    else
        curl_without_proxy -fsS -X "$method" \
            --connect-timeout "$VERIFY_CONNECT_TIMEOUT" \
            --max-time "$VERIFY_MAX_TIME" \
            "${@:3}" "$base_url$path"
    fi
}

curl_controller_api() {
    controller_api_request GET "$1" >/dev/null
}

url_encode_component() {
    python3 - "$1" <<'PY'
import sys
from urllib.parse import quote
print(quote(sys.argv[1], safe=""))
PY
}

proxy_groups_from_json() {
    python3 - "$1" <<'PY'
import json
import sys

with open(sys.argv[1], "r", encoding="utf-8") as fh:
    data = json.load(fh)

for name, proxy in (data.get("proxies") or {}).items():
    if not isinstance(proxy, dict) or proxy.get("type") != "Selector":
        continue
    choices = proxy.get("all") or []
    if choices:
        print(f"{name}\t{proxy.get('now', '')}")
PY
}

proxy_nodes_from_json() {
    python3 - "$1" "$2" <<'PY'
import json
import sys

with open(sys.argv[1], "r", encoding="utf-8") as fh:
    data = json.load(fh)

proxy = (data.get("proxies") or {}).get(sys.argv[2]) or {}
for name in proxy.get("all") or []:
    print(name)
PY
}

switch_proxy_node() {
    check_root
    check_installed
    require_commands curl mktemp
    check_systemd

    if ! command -v python3 >/dev/null 2>&1; then
        print_warning "节点切换需要 python3，尝试自动安装..."
        install_package_if_possible python3 || {
            print_error "python3 安装失败，无法使用节点切换"
            return 1
        }
    fi

    if ! systemctl is-active --quiet "$SERVICE_NAME"; then
        print_error "Mihomo 服务未运行，请先执行: $0 start"
        return 1
    fi

    local proxy_json group_choice group_row group_name current_name node_choice selected_node encoded_group encoded_node payload
    local -a group_rows node_names
    proxy_json=$(mktemp "$CONFIG_DIR/proxies.XXXXXX.json")
    if ! controller_api_request GET "/proxies" > "$proxy_json"; then
        rm -f "$proxy_json"
        print_error "无法读取 Mihomo 代理组，请检查控制 API 和 secret"
        return 1
    fi

    mapfile -t group_rows < <(proxy_groups_from_json "$proxy_json")
    if [ "${#group_rows[@]}" -eq 0 ]; then
        rm -f "$proxy_json"
        print_warning "当前没有可切换的 Selector 代理组"
        print_info "请先更新订阅配置，或确认配置中存在 type: select 的代理组"
        return 1
    fi

    echo ""
    echo "可切换的代理组:"
    local index=1
    for group_row in "${group_rows[@]}"; do
        IFS=$'\t' read -r group_name current_name <<< "$group_row"
        printf '  %d) %s（当前: %s）\n' "$index" "$group_name" "${current_name:-未选择}"
        index=$((index + 1))
    done
    read -r -p "请选择代理组 [1-${#group_rows[@]}，回车取消]: " group_choice
    if [ -z "$group_choice" ]; then
        rm -f "$proxy_json"
        return 0
    fi
    if ! [[ "$group_choice" =~ ^[0-9]+$ ]] || [ "$group_choice" -lt 1 ] || [ "$group_choice" -gt "${#group_rows[@]}" ]; then
        rm -f "$proxy_json"
        print_error "代理组编号无效"
        return 1
    fi

    group_row="${group_rows[$((group_choice - 1))]}"
    IFS=$'\t' read -r group_name current_name <<< "$group_row"
    mapfile -t node_names < <(proxy_nodes_from_json "$proxy_json" "$group_name")
    if [ "${#node_names[@]}" -eq 0 ]; then
        rm -f "$proxy_json"
        print_warning "代理组没有可用节点: $group_name"
        return 1
    fi

    echo ""
    echo "代理组 $group_name 的节点:"
    index=1
    for selected_node in "${node_names[@]}"; do
        printf '  %d) %s%s\n' "$index" "$selected_node" "$([ "$selected_node" = "$current_name" ] && printf '（当前）' || true)"
        index=$((index + 1))
    done
    read -r -p "请选择节点 [1-${#node_names[@]}，回车取消]: " node_choice
    if [ -z "$node_choice" ]; then
        rm -f "$proxy_json"
        return 0
    fi
    if ! [[ "$node_choice" =~ ^[0-9]+$ ]] || [ "$node_choice" -lt 1 ] || [ "$node_choice" -gt "${#node_names[@]}" ]; then
        rm -f "$proxy_json"
        print_error "节点编号无效"
        return 1
    fi

    selected_node="${node_names[$((node_choice - 1))]}"
    encoded_group=$(url_encode_component "$group_name")
    encoded_node=$(python3 -c 'import json,sys; print(json.dumps(sys.argv[1]))' "$selected_node")
    payload="{\"name\":$encoded_node}"
    if controller_api_request PUT "/proxies/$encoded_group" -H 'Content-Type: application/json' --data "$payload" >/dev/null; then
        print_success "代理节点已切换: $group_name -> $selected_node"
    else
        print_error "代理节点切换失败: $group_name -> $selected_node"
        rm -f "$proxy_json"
        return 1
    fi
    rm -f "$proxy_json"
}

try_proxy_access() {
    local proxy_url="$1"
    local url
    local curl_out http_code time_total err_msg ms
    local err_file

    err_file=$(mktemp /tmp/mihomo-verify-err.XXXXXX)
    trap 'rm -f "${err_file:-}"' RETURN

    for url in $VERIFY_URLS; do
        curl_out=$(curl_without_proxy -sS -o /dev/null -w '%{http_code} %{time_total}' \
            -x "$proxy_url" \
            --connect-timeout "$VERIFY_CONNECT_TIMEOUT" \
            --max-time "$VERIFY_MAX_TIME" \
            "$url" 2>"$err_file" || true)
        http_code="${curl_out%% *}"
        time_total="${curl_out#* }"
        ms=$(awk -v t="${time_total:-0}" 'BEGIN { printf "%.0f", (t + 0) * 1000 }' 2>/dev/null || echo "0")

        case "$http_code" in
            200|204|301|302|307|308)
                print_success "连通正常: $url (HTTP $http_code, ${ms}ms)"
                return 0
                ;;
            *)
                err_msg=$(tr '\n' ' ' < "$err_file" | sed 's/[[:space:]]\+/ /g; s/^ //; s/ $//')
                print_warning "探测失败: $url (HTTP ${http_code:-000}, ${ms}ms${err_msg:+, $err_msg})"
                ;;
        esac
    done

    return 1
}

probe_ip_via_proxy() {
    local proxy_url="$1"
    local ip_flag="$2"
    local url ip
    local urls="https://api.ipify.org https://ifconfig.me/ip https://icanhazip.com"
    if [ "$ip_flag" = "-6" ]; then
        urls="https://api6.ipify.org https://ifconfig.me/ip https://icanhazip.com"
    fi
    for url in $urls; do
        ip=$(curl_without_proxy -fsS "$ip_flag" \
            -x "$proxy_url" \
            --connect-timeout 5 \
            --max-time 8 \
            "$url" 2>/dev/null | tr -d '[:space:]' || true)
        if [ -n "$ip" ]; then
            echo "$ip"
            return 0
        fi
    done
    return 1
}

probe_direct_ipv4() {
    local url ip
    for url in https://api.ipify.org https://ifconfig.me/ip https://icanhazip.com; do
        ip=$(curl_without_proxy -fsS -4 \
            --connect-timeout 4 \
            --max-time 6 \
            "$url" 2>/dev/null | tr -d '[:space:]' || true)
        if [ -n "$ip" ]; then
            echo "$ip"
            return 0
        fi
    done
    return 1
}

show_verify_active_proxies() {
    local version_json proxies_json
    version_json=$(controller_api_request GET "/version" 2>/dev/null || true)
    if [ -n "$version_json" ]; then
        local core_ver
        core_ver=$(printf '%s' "$version_json" | sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
        if [ -n "$core_ver" ]; then
            print_info "Mihomo 核心版本: $core_ver"
        fi
    fi

    if ! command -v python3 >/dev/null 2>&1; then
        return 0
    fi

    proxies_json=$(mktemp /tmp/mihomo-verify-proxies.XXXXXX)
    if controller_api_request GET "/proxies" >"$proxies_json" 2>/dev/null; then
        local group_lines group_name chain leaf_node leaf_type direct_only=1 has_group=0
        group_lines=$(python3 - "$proxies_json" <<'PY'
import json, sys

with open(sys.argv[1], "r", encoding="utf-8") as fh:
    proxies = (json.load(fh) or {}).get("proxies") or {}

for name, info in proxies.items():
    if not isinstance(info, dict) or info.get("type") != "Selector":
        continue
    if not (info.get("all") or []):
        continue
    chain = []
    cur = info.get("now", "")
    seen = {name}
    leaf_type = ""
    while cur and cur not in seen:
        seen.add(cur)
        chain.append(cur)
        node = proxies.get(cur)
        if not isinstance(node, dict):
            break
        leaf_type = node.get("type", "")
        nxt = node.get("now", "")
        if nxt and nxt != cur:
            cur = nxt
        else:
            break
    leaf = chain[-1] if chain else ""
    print(f"{name}\t{' -> '.join(chain)}\t{leaf}\t{leaf_type}")
PY
        ) || true
        while IFS=$'\t' read -r group_name chain leaf_node leaf_type; do
            [ -n "$group_name" ] || continue
            has_group=1
            print_info "策略组 [$group_name]: ${chain:-未选择}${leaf_type:+ ($leaf_type)}"
            if [ "$leaf_node" != "DIRECT" ] && [ "$leaf_node" != "REJECT" ] && [ -n "$leaf_node" ]; then
                direct_only=0
                local encoded_leaf delay_json delay_ms
                encoded_leaf=$(url_encode_component "$leaf_node" 2>/dev/null || true)
                if [ -n "$encoded_leaf" ]; then
                    delay_json=$(controller_api_request GET "/proxies/${encoded_leaf}/delay?timeout=5000&url=https%3A%2F%2Fwww.gstatic.com%2Fgenerate_204" 2>/dev/null || true)
                    delay_ms=$(printf '%s' "$delay_json" | sed -n 's/.*"delay"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p')
                    if [ -n "$delay_ms" ] && [ "$delay_ms" -gt 0 ]; then
                        print_success "  └─ 节点 [$leaf_node] 延迟测试通过: ${delay_ms}ms"
                    else
                        print_warning "  └─ 节点 [$leaf_node] 延迟测试失败/超时（该节点可能不可达或握手失败）"
                    fi
                fi
            fi
        done <<< "$group_lines"
        if [ "$has_group" -eq 1 ] && [ "$direct_only" -eq 1 ]; then
            print_warning "所有策略组最终均落到 DIRECT/REJECT，流量未经过任何代理节点（请检查订阅是否包含可用节点，或用菜单 12 切换节点）"
        fi
    fi
    rm -f "$proxies_json"
}

configured_proxy_urls() {
    local mixed_port http_port socks_port found=0
    mixed_port=$(get_yaml_scalar "mixed-port")
    http_port=$(get_yaml_scalar "port")
    socks_port=$(get_yaml_scalar "socks-port")
    if [ -n "$mixed_port" ] && is_valid_tcp_port "$mixed_port"; then
        echo "http://127.0.0.1:$mixed_port"
        found=1
    fi
    if [ -n "$http_port" ] && is_valid_tcp_port "$http_port"; then
        echo "http://127.0.0.1:$http_port"
        found=1
    fi
    if [ -n "$socks_port" ] && is_valid_tcp_port "$socks_port"; then
        echo "socks5h://127.0.0.1:$socks_port"
        found=1
    fi
    if [ "$found" -eq 0 ]; then
        echo "http://127.0.0.1:7890"
    fi
}

curl_subscription() {
    curl -fsSL --globoff --proto '=http,https' --proto-redir '=http,https' \
        --retry "$SUBSCRIPTION_RETRY" --retry-delay 1 \
        --connect-timeout "$SUBSCRIPTION_CONNECT_TIMEOUT" \
        --max-time "$SUBSCRIPTION_MAX_TIME" \
        -A "$SUBSCRIPTION_USER_AGENT" "$@"
}

curl_subscription_without_proxy() {
    env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY \
        -u all_proxy -u ALL_PROXY curl -fsSL --globoff --proto '=http,https' --proto-redir '=http,https' \
        --retry "$SUBSCRIPTION_RETRY" --retry-delay 1 \
        --connect-timeout "$SUBSCRIPTION_CONNECT_TIMEOUT" \
        --max-time "$SUBSCRIPTION_MAX_TIME" \
        -A "$SUBSCRIPTION_USER_AGENT" "$@"
}

curl_download_subscription() {
    local url="$1"
    local output="$2"
    local proxy_url proxy_port seen_proxies=" "

    print_info "尝试下载订阅: 默认网络/环境代理"
    if curl_subscription -o "$output" --url "$url"; then
        return 0
    fi

    print_warning "默认网络失败，尝试直连..."
    if curl_subscription_without_proxy -o "$output" --url "$url"; then
        return 0
    fi

    for proxy_url in $(subscription_proxy_urls); do
        case "$seen_proxies" in
            *" $proxy_url "*) continue ;;
        esac
        seen_proxies="${seen_proxies}${proxy_url} "
        proxy_port=${proxy_url##*:}
        is_tcp_port_open 127.0.0.1 "$proxy_port" || continue
        print_info "尝试通过本机代理 $proxy_url 下载订阅..."
        if curl_subscription_without_proxy -x "$proxy_url" -o "$output" --url "$url"; then
            return 0
        fi
    done
    return 1
}

activate_subscription_config() {
    local backup_file="$1" rollback_file="$2" service_active=0
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        service_active=1
    fi

    if [ "$service_active" -eq 1 ] && ! systemctl restart "$SERVICE_NAME"; then
        print_error "服务重启失败，正在恢复更新前配置"
    elif ! write_private_value "$SUBSCRIPTION_FILE" "$SUBSCRIPTION_URL"; then
        print_error "订阅链接保存失败，正在恢复更新前配置"
    else
        if [ "$service_active" -eq 1 ]; then
            print_success "服务已重启"
        else
            print_info "服务当前未运行，配置已更新但未重启"
        fi
        return 0
    fi

    if [ -n "$backup_file" ]; then
        if ! cp -p -- "$backup_file" "$rollback_file" || ! mv -fT -- "$rollback_file" "$CONFIG_DIR/config.yaml"; then
            print_error "配置恢复失败，原配置备份位于 $backup_file"
        elif [ "$service_active" -eq 1 ] && ! systemctl restart "$SERVICE_NAME"; then
            print_error "恢复配置后仍无法重启服务"
        fi
    else
        rm -f -- "$CONFIG_DIR/config.yaml"
    fi
    return 1
}

update_subscription() (
    check_root
    check_installed
    require_commands curl mktemp date grep sed flock
    check_systemd

    local temp_config backup_file="" timestamp lock_fd
    mkdir -p "$CONFIG_DIR"
    # Hold the lock until the new config and its subscription link are in place.
    exec {lock_fd}< "$CONFIG_DIR"
    flock "$lock_fd"
    get_subscription_url "${1:-}"
    temp_config=$(mktemp "$CONFIG_DIR/config.yaml.download.XXXXXX")
    trap 'rm -f -- "$temp_config"' EXIT

    print_info "下载订阅配置..."
    if ! curl_download_subscription "$SUBSCRIPTION_URL" "$temp_config"; then
        print_error "订阅配置下载失败，当前配置未变更"
        print_info "请确认订阅服务可访问，且订阅链接未失效。"
        exit 1
    fi

    ensure_dashboard_config "$temp_config"
    ensure_dashboard_ui
    validate_config_file "$temp_config" || return 1

    mkdir -p "$BACKUP_DIR"
    timestamp=$(date +%Y%m%d-%H%M%S)
    if [ -f "$CONFIG_DIR/config.yaml" ]; then
        backup_file=$(mktemp "$BACKUP_DIR/config.yaml.$timestamp.XXXXXX.backup")
        cp -p "$CONFIG_DIR/config.yaml" "$backup_file"
        print_info "已备份当前配置: $backup_file"
    fi

    chmod 0644 "$temp_config"
    mv -fT -- "$temp_config" "$CONFIG_DIR/config.yaml"
    activate_subscription_config "$backup_file" "$temp_config" || return 1
    show_config_summary "$CONFIG_DIR/config.yaml"
    print_success "订阅配置更新成功"
)

enable_subscription_auto_update() (
    check_root
    check_installed
    check_systemd

    local interval_hours="${1:-24}" input_url="${2:-}" saved_url
    if ! [[ "$interval_hours" =~ ^[1-9][0-9]*$ ]]; then
        print_error "更新间隔必须是正整数小时"
        return 1
    fi
    if [ -n "$input_url" ]; then
        validate_subscription_url "$input_url" || return 1
    elif [ -s "$SUBSCRIPTION_FILE" ]; then
        IFS= read -r saved_url < "$SUBSCRIPTION_FILE" || true
        validate_subscription_url "${saved_url%$'\r'}" || return 1
    else
        print_error "请输入订阅链接，或先运行 $0 update 保存链接"
        return 1
    fi

    ensure_managed_script
    local legacy_service="$AUTO_UPDATE_SERVICE.service" legacy_state
    if grep -Fxq -- "ExecStart=$INSTALL_DIR/${SERVICE_NAME}-manager.sh update" "$SYSTEMD_UNIT_DIR/$legacy_service" 2>/dev/null; then
        # Drain the old worker before switching URLs. It predates the subscription lock.
        if systemctl is-active --quiet "$AUTO_UPDATE_TIMER"; then
            systemctl stop "$AUTO_UPDATE_TIMER"
            trap 'systemctl start "$AUTO_UPDATE_TIMER" || true' EXIT
        fi
        legacy_state=$(systemctl show --property=ActiveState "$legacy_service")
        case "$legacy_state" in
            ActiveState=activating|ActiveState=active)
                print_info "正在等待旧版订阅更新结束"
                systemctl start "$legacy_service" || true
                ;;
            ActiveState=deactivating)
                systemctl stop "$legacy_service"
                ;;
        esac
    fi
    if [ -n "$input_url" ]; then
        update_subscription "$input_url"
    fi
    write_update_units "$AUTO_UPDATE_SERVICE" "$interval_hours" update "Update Mihomo subscription" \
        INSTALL_DIR CONFIG_DIR SERVICE_NAME BINARY_NAME \
        DASHBOARD_URL DASHBOARD_BIND DASHBOARD_PORT GITHUB_PROXY_MODE GITHUB_PROXY_LIST \
        CURL_CONNECT_TIMEOUT CURL_METADATA_MAX_TIME CURL_MAX_TIME CURL_RETRY \
        CURL_LOW_SPEED_LIMIT CURL_LOW_SPEED_TIME SUBSCRIPTION_USER_AGENT SUBSCRIPTION_CONNECT_TIMEOUT \
        SUBSCRIPTION_MAX_TIME SUBSCRIPTION_RETRY CONFIG_TEST_TIMEOUT
    trap - EXIT
    print_success "订阅自动更新已启用，每 ${interval_hours} 小时执行一次"
    systemctl list-timers "$AUTO_UPDATE_TIMER" --no-pager || true
)

install_file_copy() (
    local source="$1" target="$2" mode="$3" tmp_file
    tmp_file=$(mktemp "${target}.XXXXXX") || return 1
    trap 'rm -f -- "$tmp_file"' EXIT
    install -m "$mode" -- "$source" "$tmp_file" && mv -fT -- "$tmp_file" "$target"
)

ensure_managed_script() {
    require_commands install mktemp stat realpath
    if ! [[ "$SERVICE_NAME" =~ ^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$ && "$MANAGER_STATE_DIR" =~ ^/[a-zA-Z0-9_./@+-]+$ ]] ||
       [ "$(realpath -m -- "$MANAGER_STATE_DIR")" != "$MANAGER_STATE_DIR" ]; then
        print_error "自动更新需要有效的 systemd 服务名和绝对脚本目录路径"
        return 1
    fi
    local dir="$MANAGER_STATE_DIR" parent metadata owner mode
    parent=${dir%/*}
    parent=${parent:-/}
    if [ ! -d "$parent" ]; then
        print_error "定时任务脚本的父目录不存在: $parent"
        return 1
    fi
    while [ "$dir" != / ]; do
        if [ -e "$dir" ]; then
            metadata=$(stat -c '%u %a' -- "$dir") || return 1
            read -r owner mode <<< "$metadata"
            # Root-owned sticky parents such as /tmp cannot have a root-owned child replaced.
            if [ "$owner" != 0 ] ||
               { (( 8#$mode & 022 )) && { [[ "$dir" = "$MANAGER_STATE_DIR" || "$dir" = "$parent" ]] || (( !(8#$mode & 01000) )); }; }; then
                print_error "定时任务目录及其父目录必须由 root 管理: $dir"
                return 1
            fi
        fi
        dir=${dir%/*}
        dir=${dir:-/}
    done
    if [[ -L "$AUTO_UPDATE_SCRIPT" ]] ||
       { [[ -e "$AUTO_UPDATE_SCRIPT" ]] && ! [[ -f "$AUTO_UPDATE_SCRIPT" && "$(stat -c '%u:%a' -- "$AUTO_UPDATE_SCRIPT")" = 0:700 ]]; }; then
        print_error "定时任务脚本必须是 root 独占的普通文件: $AUTO_UPDATE_SCRIPT"
        return 1
    fi
    if ! install -d -m 0700 -- "$MANAGER_STATE_DIR" ||
       { [ ! -f "$AUTO_UPDATE_SCRIPT" ] && ! install_file_copy "$0" "$AUTO_UPDATE_SCRIPT" 0700; }; then
        print_error "无法在 $MANAGER_STATE_DIR 保存定时任务脚本，请检查目录权限"
        return 1
    fi
}

write_update_units() (
    local unit="$1" hours="$2" action="$3" description="$4"
    shift 4
    local stage name
    stage=$(mktemp -d "$SYSTEMD_UNIT_DIR/.mihomo-update.XXXXXX") || {
        print_error "无法写入 systemd 单元目录 $SYSTEMD_UNIT_DIR，请检查目录权限"
        return 1
    }
    trap 'rm -rf -- "$stage"' EXIT

    cat > "$stage/$unit.service" <<EOF
[Unit]
Description=$description
Wants=network-online.target
After=network-online.target

[Service]
Type=oneshot
ExecStart=/bin/bash $AUTO_UPDATE_SCRIPT $action
EOF
    for name in MANAGER_STATE_DIR SYSTEMD_UNIT_DIR "$@"; do
        append_systemd_environment "$stage/$unit.service" "$name" "${!name}" || return 1
    done

    cat > "$stage/$unit.timer" <<EOF
[Unit]
Description=$description every $hours hours

[Timer]
OnActiveSec=5min
OnUnitActiveSec=${hours}h
Unit=$unit.service

[Install]
WantedBy=timers.target
EOF
    chmod 0644 "$stage/$unit.service" "$stage/$unit.timer"
    mv -fT -- "$stage/$unit.service" "$SYSTEMD_UNIT_DIR/$unit.service"
    mv -fT -- "$stage/$unit.timer" "$SYSTEMD_UNIT_DIR/$unit.timer"
    systemctl daemon-reload
    systemctl enable "$unit.timer"
    systemctl restart "$unit.timer"
)

disable_update_units() {
    local unit="$1"
    if [ -f "$SYSTEMD_UNIT_DIR/$unit.timer" ]; then
        systemctl disable --now "$unit.timer"
    fi
    if [ -f "$SYSTEMD_UNIT_DIR/$unit.service" ]; then
        systemctl stop "$unit.service"
    fi
    rm -f -- "$SYSTEMD_UNIT_DIR/$unit.service" "$SYSTEMD_UNIT_DIR/$unit.timer"
    systemctl daemon-reload
}

enable_script_auto_update() {
    check_root
    check_systemd
    local update_url="${1:-$DEFAULT_SCRIPT_UPDATE_URL}"
    validate_script_auto_update_url "$update_url" || return 1
    ensure_managed_script
    write_private_value "$SCRIPT_AUTO_UPDATE_URL_FILE" "$update_url"
    write_update_units "$SCRIPT_AUTO_UPDATE_SERVICE" 24 scheduled-self-update "Update Mihomo manager script" \
        SERVICE_NAME CURL_CONNECT_TIMEOUT CURL_METADATA_MAX_TIME CURL_RETRY
    print_success "管理脚本自动更新已启用，每 24 小时检查一次"
    printf '使用自动更新的管理脚本：sudo bash %s\n' "$AUTO_UPDATE_SCRIPT"
}

validate_script_auto_update_url() {
    if ! [[ "$1" =~ ^https://[^/?#[:space:]]+[^[:space:]]*$ ]]; then
        print_error "管理脚本自动更新需要有效的 HTTPS 下载地址"
        return 1
    fi
}

disable_script_auto_update() {
    check_root
    check_systemd
    disable_update_units "$SCRIPT_AUTO_UPDATE_SERVICE"
    rm -f -- "$SCRIPT_AUTO_UPDATE_URL_FILE"
    print_success "管理脚本自动更新已禁用"
}

show_update_status() {
    local unit="$1" label="$2"
    check_systemd
    if systemctl is-enabled --quiet "$unit.timer" 2>/dev/null; then
        print_success "$label 已启用"
        systemctl list-timers "$unit.timer" --no-pager || true
    else
        print_info "$label 未启用"
    fi
}

disable_subscription_auto_update() {
    check_root
    check_systemd
    disable_update_units "$AUTO_UPDATE_SERVICE"
    print_success "订阅自动更新已禁用"
}

test_config() {
    check_root
    check_installed
    [ -f "$CONFIG_DIR/config.yaml" ] || {
        print_error "配置文件不存在"
        exit 1
    }
    validate_config_file "$CONFIG_DIR/config.yaml"
    show_config_summary "$CONFIG_DIR/config.yaml"
}

verify_service() {
    check_root
    check_installed
    require_commands curl grep sed timeout
    check_systemd

    local failed=0
    local missing_proxy=0
    local proxy_count
    local provider_count
    local proxy_url
    local proxy_port
    local seen_proxies=" "
    local controller_url
    local active_proxy_url=""
    local proxy_ipv4="" proxy_ipv6="" direct_ipv4=""

    echo "=========================================="
    echo "  Mihomo 可用性全面验证"
    echo "=========================================="
    echo ""

    echo "--- [1/5] 配置文件与服务状态 ---"
    if [ ! -f "$CONFIG_DIR/config.yaml" ]; then
        print_error "配置文件不存在: $CONFIG_DIR/config.yaml"
        exit 1
    fi

    validate_config_file "$CONFIG_DIR/config.yaml" || failed=1
    show_config_summary "$CONFIG_DIR/config.yaml"
    proxy_count=$(count_config_section_items "$CONFIG_DIR/config.yaml" "proxies" "^[[:space:]]*(-[[:space:]]+)?name:[[:space:]]|^[[:space:]]*-[[:space:]]*\{[^}]*name:")
    provider_count=$(count_config_section_items "$CONFIG_DIR/config.yaml" "proxy-providers" "^[[:space:]][[:space:]][^[:space:]#][^:]*:")
    if [ "$proxy_count" -eq 0 ] && [ "$provider_count" -eq 0 ]; then
        print_warning "当前没有代理节点或代理提供器，本次只能验证 Mihomo 直连模式"
        missing_proxy=1
    fi

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        print_success "systemd 服务正在运行"
    else
        print_error "systemd 服务未运行，请先执行: $0 start"
        failed=1
    fi
    echo ""

    echo "--- [2/5] 控制 API 与当前生效节点 ---"
    controller_url=$(get_controller_base_url)
    if curl_controller_api "/version"; then
        print_success "控制 API 正常: $controller_url"
        show_verify_active_proxies
    else
        print_warning "控制 API 无法访问: $controller_url"
        print_info "如需 Web 面板，请确认 external-controller、secret 和防火墙设置"
        failed=1
    fi
    echo ""

    echo "--- [3/5] 本机代理端口监听 ---"
    for proxy_url in $(configured_proxy_urls); do
        case "$seen_proxies" in
            *" $proxy_url "*) continue ;;
        esac
        seen_proxies="${seen_proxies}${proxy_url} "
        proxy_port=${proxy_url##*:}

        if is_tcp_port_open 127.0.0.1 "$proxy_port"; then
            print_success "代理端口已监听: $proxy_url"
            [ -n "$active_proxy_url" ] || active_proxy_url="$proxy_url"
        else
            print_warning "代理端口未监听: $proxy_url"
        fi
    done

    if [ -z "$active_proxy_url" ]; then
        print_error "未检测到任何已监听的本机代理端口"
        print_info "可查看日志定位原因: journalctl -u $SERVICE_NAME -n 100 --no-pager"
        return 1
    fi
    echo ""

    echo "--- [4/5] 代理连通性与延迟测速 ($active_proxy_url) ---"
    if ! try_proxy_access "$active_proxy_url"; then
        print_error "未通过 Mihomo 网络连通性验证"
        print_info "排查建议: 1) 检查菜单 12 切换可用节点  2) 执行菜单 2 更新订阅  3) 查看日志: journalctl -u $SERVICE_NAME -n 100 --no-pager"
        return 1
    fi
    echo ""

    echo "--- [5/5] 代理出口 IP 与双栈检测 ---"
    proxy_ipv4=$(probe_ip_via_proxy "$active_proxy_url" -4 || true)
    proxy_ipv6=$(probe_ip_via_proxy "$active_proxy_url" -6 || true)
    direct_ipv4=$(probe_direct_ipv4 || true)

    if [ -n "$proxy_ipv4" ]; then
        print_success "代理出口 IPv4: $proxy_ipv4"
        if [ -n "$direct_ipv4" ]; then
            if [ "$proxy_ipv4" != "$direct_ipv4" ]; then
                print_success "出口校验通过（本机直连 IP: $direct_ipv4 -> 代理出口 IP: $proxy_ipv4）"
            else
                print_warning "代理出口 IPv4 与本机直连 IP 相同（$proxy_ipv4），请确认当前节点未处于 DIRECT 直连模式"
            fi
        fi
    else
        print_warning "未能获取代理出口 IPv4（可能探测接口受限或当前节点仅支持 IPv6）"
    fi

    if [ -n "$proxy_ipv6" ]; then
        print_success "代理出口 IPv6: $proxy_ipv6（双栈可用）"
    else
        print_info "代理出口 IPv6: 未检测到（当前节点可能为纯 IPv4 出口）"
    fi
    echo ""

    if [ "$missing_proxy" -eq 1 ]; then
        print_success "Mihomo 直连模式网络访问正常"
        print_warning "未配置代理节点，不能判定代理节点是否可用"
        return 1
    fi
    if [ "$failed" -eq 0 ]; then
        print_success "Mihomo 服务、节点代理与网络连通性验证全部通过"
        return 0
    fi
    print_warning "代理网络访问正常，但上面的基础检查仍有异常，请按提示处理"
    return 1
}

edit_config() {
    check_root
    check_installed
    require_commands date
    [ -f "$CONFIG_DIR/config.yaml" ] || {
        print_error "配置文件不存在"
        exit 1
    }

    local backup_file
    mkdir -p "$BACKUP_DIR"
    backup_file="$BACKUP_DIR/config.yaml.edit.$(date +%Y%m%d-%H%M%S).backup"
    cp -p "$CONFIG_DIR/config.yaml" "$backup_file"
    if command -v nano >/dev/null 2>&1; then
        nano "$CONFIG_DIR/config.yaml"
    elif command -v vim >/dev/null 2>&1; then
        vim "$CONFIG_DIR/config.yaml"
    elif command -v vi >/dev/null 2>&1; then
        vi "$CONFIG_DIR/config.yaml"
    else
        print_error "未找到 nano/vim/vi 编辑器"
        print_info "配置文件位置: $CONFIG_DIR/config.yaml"
        return 1
    fi

    if ! validate_config_file "$CONFIG_DIR/config.yaml"; then
        cp -p "$backup_file" "$CONFIG_DIR/config.yaml"
        print_warning "编辑后的配置无效，已恢复编辑前版本: $backup_file"
        return 1
    fi
    show_config_summary "$CONFIG_DIR/config.yaml"
    print_success "配置编辑完成"
}

install_dashboard() {
    check_root
    check_installed
    check_systemd

    [ -f "$CONFIG_DIR/config.yaml" ] || create_sample_config
    ensure_dashboard_config "$CONFIG_DIR/config.yaml"
    ensure_dashboard_ui
    validate_config_file "$CONFIG_DIR/config.yaml"

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        systemctl restart "$SERVICE_NAME"
        print_success "面板资源已修复，服务已重启"
    else
        print_success "面板资源已修复，服务当前未运行"
    fi

    print_info "脚本版本: $SCRIPT_VERSION"
    print_info "控制面板: http://服务器IP:9090/ui"
    print_warning "如果服务器有公网 IP，请在安全组/防火墙中限制 9090 访问来源"
}

uninstall_mihomo() {
    check_root
    check_systemd
    print_warning "即将卸载 Mihomo"
    read -r -p "确认继续？(y/n): " reply
    [[ "$reply" =~ ^[Yy]$ ]] || exit 0
    disable_update_units "$AUTO_UPDATE_SERVICE"
    disable_update_units "$SCRIPT_AUTO_UPDATE_SERVICE"
    rm -f -- "$AUTO_UPDATE_SCRIPT" "${AUTO_UPDATE_SCRIPT}.bak" "$SCRIPT_AUTO_UPDATE_URL_FILE"
    rmdir -- "$MANAGER_STATE_DIR" 2>/dev/null || true
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
    systemctl disable "$SERVICE_NAME" 2>/dev/null || true
    rm -f "$SYSTEMD_UNIT_DIR/${SERVICE_NAME}.service"
    systemctl daemon-reload
    rm -f "$INSTALL_DIR/$BINARY_NAME" "$INSTALL_DIR/clash-meta"
    read -r -p "是否删除配置文件？(y/n): " reply
    [[ "$reply" =~ ^[Yy]$ ]] && rm -rf "$CONFIG_DIR"
    rm -f "$SYSTEM_PROXY_FILE" "${SYSTEM_PROXY_FILE}.disabled"
    print_success "卸载完成"
}

resolve_self_script_path() {
    local self="$0"
    if command -v readlink >/dev/null 2>&1; then
        readlink -f "$self" 2>/dev/null || echo "$self"
    else
        echo "$self"
    fi
}

derive_script_update_url() {
    local explicit_url="${1:-}"
    if [ -n "$explicit_url" ]; then
        echo "$explicit_url"
        return 0
    fi
    if [ -n "$SCRIPT_UPDATE_URL" ]; then
        echo "$SCRIPT_UPDATE_URL"
        return 0
    fi
    if [ -s "$SCRIPT_UPDATE_URL_FILE" ]; then
        head -n 1 "$SCRIPT_UPDATE_URL_FILE" | tr -d '\r\n'
        return 0
    fi
    echo "$DEFAULT_SCRIPT_UPDATE_URL"
}

extract_script_version() {
    local file_path="$1"
    sed -n 's/^SCRIPT_VERSION="\${SCRIPT_VERSION:-\([^}]*\)}"$/\1/p' "$file_path" | head -n 1
}

self_update_script() (
    local explicit_url="${1:-}" scheduled="${2:-0}"
    require_commands curl bash mktemp install

    local target_script update_url tmp_file remote_version installed_version lock_fd script_mode=0755
    local -a curl_protocol_options=(--proto '=http,https' --proto-redir '=http,https')
    target_script="$(resolve_self_script_path)"
    if [ "$scheduled" -eq 1 ]; then
        check_root
        target_script="$AUTO_UPDATE_SCRIPT"
    fi
    if [ ! -f "$target_script" ]; then
        print_error "无法定位当前脚本文件（$target_script），请先将脚本保存为本地文件后再执行更新"
        exit 1
    fi
    if [ -r "$MANAGER_STATE_DIR" ]; then
        require_commands flock
        exec {lock_fd}< "$MANAGER_STATE_DIR"
        flock "$lock_fd"
    fi

    if [ "$scheduled" -eq 1 ]; then
        update_url=$(head -n 1 "$SCRIPT_AUTO_UPDATE_URL_FILE")
        validate_script_auto_update_url "$update_url" || return 1
        curl_protocol_options=(--proto '=https' --proto-redir '=https')
    else
        update_url="$(derive_script_update_url "$explicit_url")"
        if ! [[ "$update_url" =~ ^https?://[^/?#[:space:]]+[^[:space:]]*$ ]]; then
            print_error "请输入有效的 HTTP 或 HTTPS 脚本下载地址"
            return 1
        fi
    fi

    print_info "当前脚本版本: $SCRIPT_VERSION"
    print_info "正在检查管理脚本更新"

    tmp_file="$(mktemp /tmp/mihomo-manager-update.XXXXXX)"
    trap 'rm -f -- "$tmp_file"' EXIT

    if ! curl -q -fsSL --globoff "${curl_protocol_options[@]}" \
        --connect-timeout "$CURL_CONNECT_TIMEOUT" \
        --max-time "$CURL_METADATA_MAX_TIME" \
        --retry "$CURL_RETRY" \
        --url "$update_url" -o "$tmp_file"; then
        print_error "下载管理脚本失败，请检查脚本地址和网络连接"
        exit 1
    fi

    if [ ! -s "$tmp_file" ] || ! head -n 1 "$tmp_file" | grep -qE '^#!.*bash'; then
        print_error "下载的文件不是有效的 Bash 脚本（可能返回了错误页面），已取消更新"
        exit 1
    fi

    if ! grep -q "Mihomo CLI management script" "$tmp_file"; then
        print_error "下载内容校验失败（非 Mihomo 管理脚本），已取消更新"
        exit 1
    fi

    if ! bash -n "$tmp_file"; then
        print_error "下载的新脚本存在语法错误，已取消更新"
        exit 1
    fi

    remote_version="$(extract_script_version "$tmp_file")"
    if [ "$scheduled" -eq 1 ]; then
        if ! [[ "$remote_version" =~ ^[0-9]{4}\.[0-9]{2}\.[0-9]{2}$ ]]; then
            print_error "下载的管理脚本缺少有效的版本号"
            return 1
        fi
        if [ "$(tail -n 1 "$tmp_file")" != 'main "$@"' ] ||
           ! grep -q '^[[:space:]]*scheduled-self-update)' "$tmp_file"; then
            print_error "下载的管理脚本不完整或缺少自动更新入口"
            return 1
        fi
        installed_version=$(extract_script_version "$target_script")
        if ! [[ "$remote_version" > "$installed_version" ]]; then
            print_info "当前管理脚本版本为 $installed_version，远端版本为 $remote_version"
            return 0
        fi
    elif cmp -s "$target_script" "$tmp_file"; then
        print_success "当前脚本已是最新版本（${remote_version:-$SCRIPT_VERSION}）"
        return 0
    fi

    if [[ "$target_script" -ef "$AUTO_UPDATE_SCRIPT" ]]; then
        script_mode=0700
    fi
    if ! install_file_copy "$target_script" "${target_script}.bak" "$script_mode" ||
       ! install_file_copy "$tmp_file" "$target_script" "$script_mode"; then
        print_error "无法更新 $target_script，请检查文件及目录权限"
        return 1
    fi

    if [ "$scheduled" -eq 0 ] && [ "$script_mode" = 0755 ] && [ -f "$AUTO_UPDATE_SCRIPT" ]; then
        installed_version=$(extract_script_version "$AUTO_UPDATE_SCRIPT")
        if [[ "$remote_version" > "$installed_version" ]] && ! install_file_copy "$target_script" "$AUTO_UPDATE_SCRIPT" 0700; then
            print_warning "已更新 $target_script，但同步更新 $AUTO_UPDATE_SCRIPT 失败（可能被系统加固锁定）"
        fi
    fi

    if [ "$scheduled" -eq 0 ] && [ -d "$CONFIG_DIR" ] && [ -w "$CONFIG_DIR" ]; then
        write_private_value "$SCRIPT_UPDATE_URL_FILE" "$update_url" 2>/dev/null || true
    fi

    print_success "脚本更新成功: $SCRIPT_VERSION -> ${remote_version:-latest}（已备份旧版至 ${target_script}.bak）"
)

show_menu() {
    clear 2>/dev/null || true
    echo "=========================================="
    echo "       Mihomo CLI 管理脚本 (v$SCRIPT_VERSION)"
    echo "=========================================="
    echo ""

    if [ -x "$INSTALL_DIR/$BINARY_NAME" ]; then
        echo -e "${GREEN}[已安装]${NC}"
        if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet "$SERVICE_NAME" 2>/dev/null; then
            echo -e "服务状态: ${GREEN}运行中${NC}"
        else
            echo -e "服务状态: ${RED}已停止${NC}"
        fi
        if command -v systemctl >/dev/null 2>&1 && systemctl is-enabled --quiet "$SERVICE_NAME" 2>/dev/null; then
            echo -e "开机自启: ${GREEN}已启用${NC}"
        else
            echo -e "开机自启: ${YELLOW}未启用${NC}"
        fi
    else
        echo -e "${YELLOW}[未安装]${NC}"
    fi

    echo ""
    echo "  1) 安装 Mihomo"
    echo "  2) 更新订阅配置"
    echo "  3) 启动服务"
    echo "  4) 停止服务"
    echo "  5) 重启服务"
    echo "  6) 查看状态"
    echo "  7) 查看日志"
    echo "  8) 启用开机自启"
    echo "  9) 禁用开机自启"
    echo " 10) 校验配置"
    echo " 11) 验证是否可用"
    echo " 12) 切换代理节点"
    echo " 13) 修复/下载控制面板"
    echo " 14) 编辑配置"
    echo " 15) 启用登录终端代理"
    echo " 16) 停用登录终端代理"
    echo " 17) 启用订阅自动更新"
    echo " 18) 禁用订阅自动更新"
    echo " 19) 卸载 Mihomo"
    echo " 20) 显示帮助"
    echo " 21) 更新管理脚本"
    echo " 22) 启用管理脚本自动更新"
    echo " 23) 禁用管理脚本自动更新"
    echo "  0) 退出"
    echo ""
    echo "=========================================="
    echo ""
}

pause_menu() {
    echo ""
    read -r -p "按回车键继续..." _
}

run_menu_action() {
    local status=0
    set +e
    (
        set -euo pipefail
        "$@"
    )
    status=$?
    set -e
    if [ "$status" -ne 0 ]; then
        print_error "操作未完成（退出码: $status）"
    fi
    pause_menu
}

interactive_menu() {
    local choice input_url interval_hours

    if [ ! -t 0 ]; then
        show_usage
        return
    fi

    while true; do
        show_menu
        read -r -p "请选择操作 [0-23]: " choice
        echo ""

        case "$choice" in
            1)
                run_menu_action install_mihomo
                ;;
            2)
                IFS= read -rs -p "请输入订阅链接（留空使用已保存链接）: " input_url
                echo
                run_menu_action update_subscription "$input_url"
                ;;
            3)
                run_menu_action start_service
                ;;
            4)
                run_menu_action stop_service
                ;;
            5)
                run_menu_action restart_service
                ;;
            6)
                run_menu_action show_status
                ;;
            7)
                show_logs
                ;;
            8)
                run_menu_action enable_service
                ;;
            9)
                run_menu_action disable_service
                ;;
            10)
                run_menu_action test_config
                ;;
            11)
                run_menu_action verify_service
                ;;
            12)
                run_menu_action switch_proxy_node
                ;;
            13)
                run_menu_action install_dashboard
                ;;
            14)
                run_menu_action edit_config
                ;;
            15)
                run_menu_action enable_system_proxy
                ;;
            16)
                run_menu_action disable_system_proxy_file
                ;;
            17)
                read -r -p "更新间隔（小时，默认 24）: " interval_hours
                IFS= read -rs -p "新订阅链接（留空使用已保存链接）: " input_url
                echo
                run_menu_action enable_subscription_auto_update "${interval_hours:-24}" "$input_url"
                ;;
            18)
                run_menu_action disable_subscription_auto_update
                ;;
            19)
                run_menu_action uninstall_mihomo
                ;;
            20)
                run_menu_action show_usage
                ;;
            21)
                local default_update_url input_update_url
                default_update_url="$(derive_script_update_url "")"
                read -r -p "脚本下载地址（回车默认: $default_update_url）: " input_update_url
                run_menu_action self_update_script "${input_update_url:-}"
                ;;
            22)
                IFS= read -rs -p "可信的 HTTPS 脚本下载地址（留空使用 Vpanel GitHub 仓库）: " input_url
                echo
                run_menu_action enable_script_auto_update "$input_url"
                ;;
            23)
                run_menu_action disable_script_auto_update
                ;;
            0)
                print_info "退出脚本"
                exit 0
                ;;
            *)
                print_error "无效的选择"
                pause_menu
                ;;
        esac
    done
}

show_usage() {
    cat <<EOF

==========================================
  Mihomo CLI 管理脚本
==========================================

使用方法:
  $0 menu
  $0 install
  $0 update [订阅链接]
  $0 auto-update enable [小时] [订阅链接]
  $0 auto-update disable|status
  $0 script-auto-update enable [可信的 HTTPS 脚本下载地址]
  $0 script-auto-update disable|status
  $0 start|stop|restart|status|logs
  $0 enable|disable
  $0 test
  $0 verify
  $0 switch
  $0 edit
  $0 dashboard
  $0 proxy on|off
  $0 self-update [脚本地址]
  $0 uninstall

常用示例:
  sudo bash $0
  sudo bash $0 install
  sudo bash $0 update "https://example.com/sub?format=clashmeta"
  sudo bash $0 auto-update enable 24
  sudo bash $0 script-auto-update enable
  sudo bash $0 self-update
  sudo bash $0 verify
  sudo systemctl status $SERVICE_NAME

下载环境变量:
  MIHOMO_VERSION=v1.19.29
  MIHOMO_VARIANT=compatible
  GITHUB_PROXY_MODE=cn|direct|proxy
  CLASH_META_GITHUB_PROXY=https://gh.llkk.cc/
  GITHUB_PROXY_LIST='https://gh.llkk.cc/ https://ghfast.top/ ...'
  MIHOMO_DOWNLOAD_URL=https://example.com/mihomo-linux-amd64-compatible-v1.19.24.gz
  DASHBOARD_URL=https://github.com/MetaCubeX/metacubexd/archive/refs/heads/gh-pages.zip
  CURL_METADATA_MAX_TIME=20
  CURL_LOW_SPEED_LIMIT=10240
  CURL_LOW_SPEED_TIME=20
  VERIFY_URLS='https://www.google.com/generate_204 ...'

脚本版本: $SCRIPT_VERSION
配置文件: $CONFIG_DIR/config.yaml
订阅链接: $SUBSCRIPTION_FILE
配置备份: $BACKUP_DIR
面板目录: $DASHBOARD_DIR
控制面板: http://服务器IP:9090/ui
注意: 9090 监听外网时请限制访问来源，避免控制接口暴露。

EOF
}

main() {
    case "${1:-menu}" in
        menu) interactive_menu ;;
        install) install_mihomo ;;
        uninstall) uninstall_mihomo ;;
        start) start_service ;;
        stop) stop_service ;;
        restart) restart_service ;;
        status) show_status ;;
        logs) show_logs ;;
        enable) enable_service ;;
        disable) disable_service ;;
        update) update_subscription "${2:-}" ;;
        auto-update)
            case "${2:-status}" in
                enable) enable_subscription_auto_update "${3:-24}" "${4:-}" ;;
                disable) disable_subscription_auto_update ;;
                status) show_update_status "$AUTO_UPDATE_SERVICE" "订阅自动更新" ;;
                *) print_error "用法: $0 auto-update enable [小时] [订阅链接] 或 auto-update disable|status"; exit 1 ;;
            esac
            ;;
        script-auto-update)
            case "${2:-status}" in
                enable) enable_script_auto_update "${3:-}" ;;
                disable) disable_script_auto_update ;;
                status) show_update_status "$SCRIPT_AUTO_UPDATE_SERVICE" "管理脚本自动更新" ;;
                *) print_error "用法: $0 script-auto-update enable [HTTPS 地址] 或 script-auto-update disable|status"; exit 1 ;;
            esac
            ;;
        test) test_config ;;
        verify) verify_service ;;
        switch|node) switch_proxy_node ;;
        edit) edit_config ;;
        dashboard) install_dashboard ;;
        proxy)
            case "${2:-}" in
                on|enable) enable_system_proxy ;;
                off|disable) disable_system_proxy_file ;;
                *) print_error "用法: $0 proxy on|off"; exit 1 ;;
            esac
            ;;
        self-update|update-script|upgrade-script) self_update_script "${2:-}" ;;
        scheduled-self-update) self_update_script "" 1 ;;
        help|--help|-h|"") show_usage ;;
        *)
            print_error "未知命令: $1"
            show_usage
            exit 1
            ;;
    esac
}

main "$@"
