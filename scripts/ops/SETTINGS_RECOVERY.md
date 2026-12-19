# 面板维护与恢复

新版本使用软删除。删除用户时清理登录凭据、订阅和运行中的代理，保留财务往来和已归档的用户 ID。节点历史不会被重新调度。迁移只复制业务数据，登录会话需重新建立。MySQL 与 PostgreSQL 目标必须提供主机名匹配、面板信任的 TLS 证书。

## 既有 SQLite 异常

先停写，并使用 SQLite 在线备份接口制作独立、已检查的原库快照。使用 scripts/db/archive_missing_parents.py 对副本演练，显式传入确认缺失的用户和节点 ID 及外键异常总数。脚本仅支持订单、余额流水、已兑换礼品卡和节点操作，其他异常会回滚。省略 --apply 时只读核对。执行前须留存原数据库和部署镜像。归档时间表示补档时间，无法推断原姓名、余额或设备地址。

## 重启

修改监听地址、端口、证书时会预检。容器应显式提供 VPANEL_PUBLISH_PORT 与 V_SERVER_PORT。反向代理负责 HTTPS 时面板证书留空。回源 TLS 使用不同域名时，可在部署环境设置 VPANEL_ORIGIN_TLS_NAME。进程启动时自检本地 /health，失败后尝试上次可用的监听配置。若两套配置都不可用，需从部署环境修复占用、映射或证书文件。健康检查不能替代外网链路验证。

## Mac 异地副本

使用可信的 age 和 age-keygen。在 Mac 本地创建权限为 700 的 ~/Library/Application Support/VPanelBackup 及其 bin、archives 子目录。放置 bin/age，使用 age-keygen -o 生成权限为 600 的 identity.txt，用 age-keygen -y 导出 recipient.txt。勿覆盖已有密钥。验证 1panel SSH 别名可批处理访问，然后运行 python3 scripts/ops/install-backup-macos.py。任务在登录和每日 03:40、09:40、15:40、21:40 尝试拉取最新已校验的定时快照，成功后去重。Mac 离线期间无法接收新备份。

传输通过 SSH，压缩流直接进入 age，落盘只有密文。包含数据库、配置卷、Compose、证书和 ACME 目录。完成解密和归档目录检查才发布，自动副本保留 14 天，手工检查点单独保留。通过 backup.log 查看任务结果。密钥丢失将无法恢复，按所有者要求只保存在此 Mac。

在隔离目录用 bin/age -d -i identity.txt archives/文件名.tar.gz.age | tar -xzf - 解包。检查数据库 integrity_check 与 foreign_key_check。先隔离网络，保持原有配置和密钥，校验账户及订阅后再切换。诊断用修复前检查点可能含已知历史异常，不能作为干净快照使用。
