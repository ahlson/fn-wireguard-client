# 安全说明

## 权限模型

- `config/privilege` 使用官方字段 `defaults.run-as=root` + `username`/`groupname`。这是官方文档「Root 模式」支持的用法（生命周期脚本以 root 运行，准备特权资源）。
- **Web 服务不以 root 运行**：`cmd/main` 用官方文档给出的 `runuser -u "$TRIM_USERNAME"` 把 Web 后端降权到非特权包用户 `fnwg_client`；只有受限 Helper 保持 root。
- 未声明、也未伪造任何官方不存在的 capability / namespace 字段；没有 `sudo NOPASSWD: ALL`，没有 setcap 流程，没有关闭 fnOS 安全机制。
- 因使用 `run-as=root`，本应用按官方 FAQ 属于不能上架应用中心的类别，仅作本地手动安装/自用调试包。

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

## 受限 Helper（root 网络操作）

- Helper 是独立二进制 `fnwg-helper`，以 root 运行，只监听数据目录下的 Unix Socket `helper.sock`，不监听任何 TCP 端口。
- Socket 权限 `0660 root:fnwg_client`（真机确认为 `root:AppUsers` GID 901），只有非特权的 Web 包用户可以连接；其他本地用户无法访问。
- 只提供 4 个预定义 RPC：`apply`（连接）、`disconnect`（断开）、`status`（只读）、`health`（健康检查）。**没有任何 Shell 执行、任意命令、任意文件读写接口**。
- 所有参数在 Helper 内独立重新校验（纵深防御，不信任 Web 层）：接口名硬编码 `wg-fn`，密钥必须 32 字节 Base64，CIDR/Endpoint/MTU/Keepalive 严格校验，默认路由 `0.0.0.0/0`、`::/0` 跳过。
- WireGuard 配置用 `wgctrl`（netlink）直接写入内核，接口/地址/路由用 `netlink` 库；全程无字符串拼接命令、无 `exec.Command` 调用 Shell。
- 请求体限制 1 MiB，HTTP 超时与非特权 Web 相同。

## 网络影响面

- 只创建/删除 `wg-fn` 一个接口；不读取、不修改用户的 Docker WireGuard 容器或其密钥。
- 只写入 AllowedIPs 对应的分流路由到 `wg-fn`；**不改默认网关**，不碰 Docker 网络、fnOS 管理网卡、现有 WireGuard 接口。
- 不执行 `ip route flush`。每个被添加的路由记录在 `managed-routes.json`，断开/停止/卸载时逐条精确删除。
- apply 过程中任一步失败会 `defer` 自动回滚（删除刚创建的接口与路由），不留半连接状态。
- 升级/卸载默认保留用户配置与密钥，只清理网络接口与路由。

## 真机验证情况

- 已在 fnOS 测试机（内核 6.18.18）验证：Socket 权限、网关 Header 转发、CSRF、root Helper 建接口/配密钥/写路由、真实握手、真实收发流量、隧道 ping 连通、精确回滚。详见 [`testing-report.md`](testing-report.md)。
- 后端单测 12 项通过；Helper 单测 8 组在真机 Linux 运行通过（含命令注入、非法密钥、路径穿越、默认路由识别）。

## 未覆盖风险

- 未验证 HTTPS 部署下的 Cookie SameSite 行为（iframe 跨站场景需实测）。
- 未验证多 Peer、IPv6 端到端、以及真实公网 WireGuard 服务端的长时间稳定性。
- `--nosign` 包未签名，仅本地调试；上架需官方能力声明与签名证书。
