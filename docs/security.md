# 安全说明

## 权限模型

- `config/privilege` 使用官方字段 `defaults.run-as=package`、`username`、`groupname`；没有使用 root 运行 Web 服务。
- 未声明、也未伪造任何官方不存在的 capability、helper、namespace 字段。
- 没有 `sudo NOPASSWD: ALL`，没有 setcap 流程，没有关闭 fnOS 安全机制。

## 网关与认证

- 服务只监听应用目录下的 Unix Socket，由 fnOS 统一网关转发；网关校验 NAS 登录态。
- 所有请求必须带 `X-Trim-Userid`；所有修改操作额外要求 `X-Trim-Isadmin=true`。
- CSRF：GET `/api/v1/system` 下发 `fnwg_csrf` Cookie（HttpOnly、SameSite=Strict）与 `X-CSRF-Token` 响应头；修改请求必须同时提交 Cookie 与同名 Header。
- 请求体上限 1 MiB；HTTP Server 设置了 ReadHeaderTimeout 5s、ReadTimeout 10s、WriteTimeout 30s、IdleTimeout 60s。

## 私钥与配置保护

- 配置文件写入 `TRIM_PKGVAR`，目录 0700、文件 0600，采用临时文件 + 原子重命名。
- API 响应不返回私钥或预共享密钥，只返回是否存在和 8 字节 SHA256 指纹。
- 结构化日志不记录请求体、密钥、令牌；日志读取接口再次对疑似密钥字符串执行 `[REDACTED]` 替换。
- 用户可见错误写入 `TRIM_TEMP_LOGFILE`，内容不含敏感信息。

## 输入校验

- WireGuard 配置解析只接受结构化字段；`PreUp`/`PostUp`/`PreDown`/`PostDown` 直接拒绝。
- 私钥、公钥、预共享密钥必须为 32 字节 Base64。
- Endpoint 校验主机与端口范围，拒绝 Shell 元字符与命令替换。
- Address / AllowedIPs 必须是合法 CIDR；MTU 1280–9000；PersistentKeepalive 0–65535。
- 配置 ID 只允许 32 位小写十六进制；所有文件读写都由服务端构造路径，拒绝 `../`、绝对路径与符号链接式 ID。
- 没有任意 Shell API、任意文件读写 API、任意命令执行接口。

## 网络影响面

- 当前版本不创建接口、不写路由、不改 DNS、不改默认网关。
- 不读取、不修改用户的 Docker WireGuard 容器或其密钥。
- 不执行 `ip route flush`；生命周期脚本只清理本应用 Socket 与 PID 文件。
- 升级/卸载默认保留用户数据。

## 未覆盖风险

- 尚未在真实 fnOS 上验证 Socket 权限与网关 Header 转发细节。
- 尚未验证统一网关在 HTTPS / HTTP 两种部署下的 Cookie 行为。
- 网络控制能力获批后，需要重新做完整的威胁建模与 Helper 权限测试；当前文档不覆盖未来 Helper。
