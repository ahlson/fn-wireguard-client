# 测试报告

日期：2026-12-05
环境：构建机 Windows / Git Bash（Node v22.23.4，Go 1.23.12，fnpack 1.3.4）；**真机验证环境 fnOS 测试机 192.168.2.242，内核 6.18.18.c1274-trim，x86_64**。第三节记录了真机安装、黑屏与完整网络控制的验证过程。

## 一、自动化测试

命令：`cd backend && ../tools/go/bin/go test ./... -v`

结果：**11 项通过，1 项跳过（Windows 上 POSIX 文件模式不可验证）**。

| 测试 | 结果 | 覆盖内容 |
| --- | --- | --- |
| TestParseValidConf | PASS | 合法 .conf 解析 |
| TestParseRejectsCommandHooks | PASS | PreUp/PostUp/PreDown/PostDown 全部拒绝 |
| TestParseRejectsInvalidValues | PASS | 非法密钥、端口、命令注入、子Shell、CIDR、MTU、Keepalive |
| TestPublicViewRedactsSecrets | PASS | 私钥脱敏、指纹生成 |
| TestStoreRejectsPathTraversal | PASS | `../`、绝对路径形式 ID 被拒绝 |
| TestStoreFileMode | SKIP | Windows 无法验证 0600，需在 Linux 真机复核 |
| TestAPIRequiresGatewayAuth | PASS | 缺少网关用户身份返回 401 |
| TestAPIRequiresAdminAndCSRF | PASS | 非管理员 403、缺少 CSRF Token 403 |
| TestNetworkControlEndpointsUnavailable | PASS | connect/disconnect/reconnect 返回 501 + 稳定错误码 |
| TestProfileCRUDAndImport | PASS | 导入、列表、读取、更新、删除；响应不泄露私钥 |
| TestImportRejectsHooksAndTraversalID | PASS | 导入钩子拒绝、路径穿越不成功 |
| TestDiagnosticsAndStatusStates | PASS | 诊断只读、四态状态字段齐全 |

## 二、构建验证

命令：`bash build.sh`

| 步骤 | 结果 |
| --- | --- |
| React + TypeScript + Vite 构建 | PASS（35 modules，产物 3 个文件） |
| Go 交叉编译 linux/amd64 | PASS |
| ELF 架构校验 | PASS（64 位 little-endian x86_64） |
| manifest 必填字段校验 | PASS |
| config/privilege、config/resource、app/ui/config JSON 校验 | PASS |
| fnpack build --nosign | PASS |
| SHA256 生成 | PASS |
| FPK 内容核验 | PASS：`app.tgz`、`cmd/`、`config/`、`manifest`、图标齐全；`app.tgz` 内含 `server/fnwg-server`、`ui/index.html`、`ui/assets` |
| Helper 编译 | SKIP：按闸门判定停止网络控制开发 |

产物：

- `dist/fn-wireguard-client-x86_64.fpk`（2.6 MB）
- SHA256：`7c97828446a1e3762f2e6d486bf773c8addbfdbeee0a6eedb7c3ab5c4cb52b0e`

> `--nosign` 包仅用于本地调试，不能上架。

## 三、真机验证（部分执行）

### 3.1 首次安装失败与修复（2026-12-05）

- 环境：用户提供 fnOS 测试虚拟机 `http://192.168.2.242`（仅测试用途），上传 FPK 后安装失败。
- 现象：控制面板弹窗「无法安装 fn-wireguard-client / 安装失败：无法创建应用数据目录。」
- 根因：该错误文案来自本应用 `cmd/install_init` 脚本自身。安装前阶段 `TRIM_PKGVAR` 尚未由系统创建，脚本强行 `mkdir -p` 失败后 `exit 1` 中止安装。官方模板在 `install_init` 阶段只做 `exit 0`。
- 修复：`cmd/install_init` 恢复为无副作用的 `exit 0`；数据目录初始化移到 `cmd/install_callback`（安装文件之后，`TRIM_PKGVAR` 已就绪），并对 mkdir/chmod 使用 `|| true` 容错，目录创建失败不阻断安装。
- 复验：重新执行 `bash build.sh` 全链路通过；从 FPK 中解出 `cmd/install_init` 与 `cmd/install_callback` 确认已为修复版。**尚需用户在该测试机重新上传安装以确认弹窗消失。**

### 3.2 打开后黑屏与修复（2026-12-05）

- 现象：安装成功后，从 fnOS 桌面打开应用，标题栏出现但内容区全黑。
- 诊断：后端进程、Unix Socket、静态资源、带网关 Header 的 API 均正常（直接 curl Socket 全部 200/正确 JSON）。但 `logs/app.log` 没有任何来自真实窗口的 API 请求记录。查看 nginx `access.log` 找到铁证：
  - `GET /app/fn-wireguard-client` → 200（HTML 正常返回）
  - `GET /app/assets/index-*.js` → **404**
  - `GET /app/assets/index-*.css` → **404**
- 根因：`vite.config.ts` 使用 `base: './'`，产物 HTML 里是 `./assets/...` 相对路径。统一网关下 iframe 地址为 `/app/fn-wireguard-client`（无尾斜杠），浏览器把 `./assets/...` 解析为 `/app/assets/...`，JS/CSS 全部 404，React 无法挂载，表现为黑屏。`api.ts` 里的 `fetch('api/v1/...')` 同样会被解析成 `/app/api/v1/...`。
- 修复：
  - `vite.config.ts`：`base` 改为 `/app/fn-wireguard-client/`（与 gatewayPrefix 一致），产物改用绝对路径。
  - `src/api.ts`：新增 `API_BASE = '/app/fn-wireguard-client/api/v1/'`，`get`/`mutate` 全部改用该绝对前缀。
- 复验：重新 `bash build.sh` 全链路通过；新 HTML 引用 `/app/fn-wireguard-client/assets/index-DMBRICqK.js`；通过 Socket 验证该绝对路径 JS=200、CSS=200，旧 404 路径不再被引用。新前端产物已部署到测试机 `ui/` 目录用于即时验证。
- 待用户刷新浏览器（建议强制刷新清缓存）确认界面正常显示。

### 3.3 网关鉴权 Header 真机确认

- 直接 curl Socket 不带 Header → `401 UNAUTHENTICATED`；带 `X-Trim-Userid`/`X-Trim-IsAdmin` → `/status`、`/system` 返回正确 JSON，CSRF Token 正常下发。证明网关鉴权模型在真机上按预期工作。

### 3.4 当时未验证、后由第五节覆盖

本节记录的是恢复网络控制开发之前的验证状态。以下条件在第五节中已补做：

- 统一网关 Header 转发与 Socket 权限（3.3 与 5.3/5.5 已验证）。
- 导入配置、创建 `wg-fn`、连接、握手与流量（5.3/5.5 已验证）。
- 访问 VPN 目标网段、断开（5.3 已验证 ping 连通与断开清理）。
- fnOS 内核 WireGuard 模块（5.1 已验证 Live）。

**仍未执行的真机验证**（保留，不声称已验证）：

- NAS 重启后应用自动启动与 auto_connect 自动重连的实际触发（真机未重启）。
- 应用升级流程、卸载流程的端到端执行。
- 长时间稳定性、多 Peer、IPv6 端到端。
- `TestStoreFileMode` 在 Linux 上 0600 权限的自动化断言（真机观察到配置目录 0700、helper Socket 0660，属主正确）。

## 四、阶段结论（恢复网络控制开发前）

当时的交付物是不启用网络控制的安全基线版本。**该结论已被第五节真机验证取代**：网络控制功能随后恢复实现并验证通过，见第五节。

---

## 五、网络控制功能真机验证（2026-12-05，恢复开发后）

用户选择"完整网络控制"后，基于真机证据恢复开发。架构：`root Helper + 非特权 Web + 受限 Unix Socket`。以下均在 fnOS 测试机上实测。

### 5.1 环境实测

| 检查 | 结果 |
| --- | --- |
| WireGuard 内核模块 | `wireguard`/`libcurve25519`/`libchacha20poly1305` 在 `/proc/modules` 中 Live |
| iproute2 | iproute2-6.1.0 |
| `wg` 命令 | 缺失 → Helper 改用 Go wgctrl(netlink)，不依赖用户态工具 |
| 普通用户建接口 | Operation not permitted（证明必须 root Helper） |

### 5.2 Helper 单元测试（真机 Linux 运行）

编译 `GOOS=linux go test -c` 后在测试机执行：**8 组全部 PASS**。

| 测试 | 覆盖 |
| --- | --- |
| TestValidateApplyRequestValid | 合法配置通过 |
| TestValidateRejectsCommandInjection | endpoint/address/CIDR 命令注入全部拒绝 |
| TestValidateRejectsInvalidKeys | 非法私钥/公钥拒绝 |
| TestValidateRejectsInvalidMTU | MTU 越界拒绝 |
| TestValidateRejectsBadEndpoint | 非法 Endpoint 拒绝 |
| TestValidateRejectsPathTraversalLikeCIDR | 路径穿越形式地址拒绝 |
| TestInterfaceNameIsFixed | 接口名硬编码 wg-fn 不可变 |
| TestIsDefaultRoute | 默认路由识别（分流模式跳过） |

> 后端单测 `cd backend && ../tools/go/bin/go test ./...`：**12 项通过**。

### 5.3 Helper 直接调用验证

- `POST /rpc/apply` → `{"ok":true}`，内核出现 `wg-fn`（UP, POINTOPOINT），地址 `10.99.0.2/32`，MTU 1420，路由 `10.99.1.0/24 dev wg-fn`。
- `GET /rpc/status` → 真实读回 public_key、listen_port、Peer endpoint/allowed_ips/keepalive、MTU、真实收发字节；`has_handshake` 初始为 false（不误报）。
- **真实握手**：在测试机临时起 WireGuard 对端后，`has_handshake=true`、`last_handshake=2026-12-05T07:57:53Z`、`transmit_bytes=212`、`receive_bytes=92`。
- **隧道连通**：`ping -c 3 10.99.1.1` → 3 发 3 收，0% 丢包，avg 0.024ms。
- `POST /rpc/disconnect` → wg-fn 接口删除、`10.99` 路由清除，系统路由表无残留。
- Helper Socket 权限实测 `srw-rw---- root:AppUsers(901)`，符合 `0660 root:fnwg_client` 设计。

### 5.4 双进程启动验证

以 root 执行 `cmd/main start`（带 TRIM 环境变量）：

- Helper（PID 5535）：root 运行，监听 `helper.sock`。
- Web（PID 5549）：经 `runuser -u fnwg_client` 降权运行，监听 `app.sock`。
- 两个 Socket 权限均符合设计；日志正确记录启动过程；`status` 子命令正常。

### 5.5 Web API 端到端验证（网关 Header + CSRF）

- `GET /api/v1/system` → `network_control.available=true, mode=root-helper`（Web 正确识别 Helper）。
- `POST /api/v1/profiles/import`（带 CSRF）→ 配置成功保存，私钥脱敏返回指纹。
- `POST /api/v1/connect`（带 profile_id）→ `{"ok":true,"message":"已连接 ..."}`。
- `GET /api/v1/status` → active_profile、四态真实数据、runtime（public_key/listen_port/MTU/地址/路由/字节）全部正确；内核 wg-fn 与路由同步生效。
- 全部测试后已清理：无残留 wg 接口、无测试路由、无对端接口。

### 5.6 结论

**网络控制功能通过真机端到端验证**：导入配置 → 创建 wg-fn → 连接 → 真实握手 → 真实收发流量 → 隧道 ping 可达 → 断开精确清理，全部成立；且不触碰 Docker 网络、默认网关与现有 WireGuard 客户端。此前"网络控制不可用"的限制已解除（详见 permissions.md 第八节）。

限制：本包为 `--nosign` 调试包，使用 `run-as=root`，按官方 FAQ 不能上架应用中心；上架需官方受控能力声明 + 签名证书。

## 六、重装后 "Web 后端异常退出" 修复（2026-12-05）

### 6.1 现象与根因

用户反馈 fnOS 应用详情页弹窗"无法启用 fn-wireguard-client：启动失败：Web 后端异常退出"。`info.log` 显示：

```
panic: open /vol1/@appdata/fn-wireguard-client/logs/app.log: permission denied
```

根因：fnOS 安装/升级会把 `TRIM_PKGVAR`（`/vol1/@appdata/fn-wireguard-client`）重置为 `root:root 0700`，而 Web 后端以降权用户 `fnwg_client`（uid 999 / gid 901 AppUsers）运行，无法进入目录写日志。`cmd/main` 原先只 `mkdir` 未修正属主；此前 15:58 能启动是手工改过权限，重装后被打回原形。另有次要问题：SSH 会话 PATH 缺 `/usr/sbin`，`command -v runuser` 找不到而 fallback 到需密码的 `su`。

### 6.2 修复

1. `cmd/main` 启动 Web 前新增 `chown -R <RUN_USER>:<gid> ${DATA_DIR}` + `chmod -R u+rwX`，确保降权用户可读写日志、配置与数据。
2. `runuser` 查找增加 `/usr/sbin/runuser`、`/sbin/runuser` 绝对路径回退。
3. 后端 `NewLogger` 在日志目录不可写时降级到 stderr（由生命周期脚本重定向到 info.log），不再因权限问题 panic；同步更新测试调用点。

### 6.3 真机复验（模拟重装 root:root 700 状态）

- 手工将 `TRIM_PKGVAR` 全树重置为 root:root 700 后，以 root 执行修复后 `cmd/main start`：**`START_EXIT=0`**。
- 启动后目录属主变为 `fnwg_client:AppUsers 700`，`app.log` 可正常追加。
- Helper（root）与 Web（runuser 降权）双进程均存活；`app.sock` = `fnwg_client:AppUsers 660`，`helper.sock` = `root:AppUsers 660`。
- 网关身份 API：`GET /api/v1/system` 返回 `network_control.available=true, mode=root-helper`；`GET /api/v1/status`、`GET /api/v1/profiles` 均正常返回真实数据。

最终包 SHA256：`5eb9abfdc8bd76b8fb56dc9ad23620b68bead3357027f3b724929fa075c2275a`，已上传测试机 `/tmp/fn-wireguard-client-v0.4.fpk`。

结论：重装/升级导致的权限重置问题已修复；仍需用户在 fnOS 界面**卸载后重新安装此包**，因为 fnOS 会把旧包脚本缓存到内部位置。
