# 订阅链接地址配置指南

## 问题现象

订阅链接显示为 `http://localhost:8080/api/subscription/xxx` 或 `http://0.0.0.0:8080/api/subscription/xxx`，无法在外网访问。

## 解决方案

### 方法一：在管理后台直接配置（推荐，立即热生效）

1. 登录管理后台 → 进入 **系统设置 → 配置管理 → 服务器配置**；
2. 填写 **对外访问地址**（如 `https://your-domain.com`，仅填协议 + 域名 + 可选端口，不含路径）并保存，**保存后立即热生效，无需重启面板**；
3. 若使用 Cloudflare Tunnel，可在 **系统设置 → 配置管理 → Tunnel 隧道** 填写隧道公网地址并开启「自动联动公网地址」，保存时会自动同步到对外访问地址与 CORS 来源。

也可以通过管理员 API 更新（`PUT /api/settings`）：

```bash
curl -X PUT http://localhost:8080/api/settings \
  -H "Authorization: Bearer YOUR_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"public_url": "https://your-domain.com"}'
```

### 方法二：配置环境变量

在启动 Panel 前设置环境变量（`deployments/docker/.env` 或 systemd）：

```bash
export V_SERVER_PUBLIC_URL="https://your-domain.com"
# 兼容旧变量名：V_SERVER_BASE_URL
```

### 方法三：配置 Nginx 反向代理

确保 Nginx 正确传递请求头：

```nginx
server {
    listen 80;
    server_name your-domain.com;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-Host $host;
    }
}
```

**关键配置：**
- `X-Forwarded-Proto` - 协议（http/https）
- `X-Forwarded-Host` - 域名

## 优先级

1. **系统设置中的 `public_url`**（后台保存立即生效，支持与 Tunnel 联动）
2. **环境变量 `V_SERVER_PUBLIC_URL` / `V_SERVER_BASE_URL`**
3. **请求头** `X-Forwarded-Host` + `X-Forwarded-Proto`（仅对受信任私网反代生效）
4. **自动构建** - `http(s)://host:port`（最低优先级，可能不准确）

## 验证配置

访问订阅管理页面，检查订阅链接是否正确显示为你的域名。

正确示例：`https://your-domain.com/api/subscription/abc123`
错误示例：`http://localhost:8080/api/subscription/abc123`
