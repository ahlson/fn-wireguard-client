# 故障排查

## 控制面板打不开

1. 确认应用在应用中心显示为“运行中”；`cmd/main status` 应返回 0。
2. 查看 `${TRIM_PKGVAR}/info.log`，确认是否出现“网关 Socket 未能在 20 秒内就绪”。
3. 确认 `${TRIM_APPDEST}/app.sock` 存在，且 `app/ui/config` 中的 `gatewayPrefix` 与 `gatewaySocket` 未改动。
4. 通过 NAS 域名加 `/app/fn-wireguard-client` 访问，不要直接用独立端口访问。

## 提示“缺少网关用户身份”

应用只允许通过 fnOS 统一网关访问。网关会注入 `X-Trim-Userid` / `X-Trim-Isadmin` / `X-Trim-Username`。直接访问 Unix Socket 或绕过网关的反向代理不会带这些 Header，请求会被拒绝（401）。

## 提示“需要管理员身份”或“CSRF Token 无效”

- 只有管理员可以执行导入、更新、删除、设置修改等操作。
- 前端先请求 `/api/v1/system` 获取 CSRF Token 与 Cookie，再在修改请求中带 `X-CSRF-Token`。
- 若浏览器禁用了 Cookie，或页面缓存了旧 Token，刷新页面后重试。

## 点击连接/断开/重连没有效果

这是预期行为。当前版本网络控制未启用，接口返回 `501 NETWORK_CONTROL_UNAVAILABLE`。原因与官方能力调查见 [`permissions.md`](permissions.md)。

## 诊断显示内核模块或工具缺失

系统诊断只读取信息：读取 `/proc/modules`、`/proc/sys/kernel/osrelease`，用 `exec.LookPath` 查找 `wg` / `ip`，检查 `/dev/net/tun`。它不会尝试安装工具或加载模块。缺失项需要在真实 fnOS 上由管理员确认。

## 配置导入失败

常见原因：

- 缺少 `[Interface]` 或 `[Peer]` 段。
- `PrivateKey` / `PublicKey` / `PresharedKey` 不是 32 字节 Base64。
- `Endpoint` 不是合法 `主机:端口`。
- `Address` / `AllowedIPs` 不是合法 CIDR。
- `MTU` 不在 1280–9000，`PersistentKeepalive` 不在 0–65535。
- 配置包含 `PreUp` / `PostUp` / `PreDown` / `PostDown` 命令钩子（一律拒绝）。

导入错误会显示具体行号，原始配置不会写入日志。

## 日志中出现 `[REDACTED]`

这是日志脱敏字符，表示命中了疑似密钥或令牌的字符串，属于正常保护行为。

## 升级后配置丢失

`upgrade_init` 会在 `TRIM_TEMP_UPGRADE_FOLDER` 可用时备份 `TRIM_PKGVAR` 到 `fnwg-userdata/`；`upgrade_callback` 会保留用户数据目录。如仍异常，请从备份恢复，不要修改配置文件的 0600 权限。
