# 测试报告

日期：2026-12-05
环境：Windows / Git Bash，Node v22.23.4，Go 1.23.12，fnpack 1.3.4。**无 fnOS 真机**。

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

### 3.4 未执行的真机验证

以下项目**仍没有在真实 fnOS 设备上验证**，因此本文不声称 FPK 已可用：

- 安装 FPK、启动应用、打开控制面板。
- 统一网关 Header 转发与 Socket 权限（0660 是否足够）。
- 导入配置、创建 `wg-fn`、连接服务端、查看握手与流量（当前版本不实现）。
- 访问 VPN 目标网段、断开、重启后自动启动、升级、卸载。
- 证明不影响 Docker 网络、fnOS 管理网卡和现有 WireGuard 客户端。
- `TestStoreFileMode` 对应的 0600 权限在 Linux 上的实际表现。
- fnOS 内核 WireGuard 模块与 wireguard-tools 是否存在。

真机只读检查清单见 [`permissions.md`](permissions.md) 第五节。

## 四、结论

当前交付物是一个**可构建、可安装调试、具备完整配置管理与控制面板的安全基线版本**，网络控制功能被有意禁用，且所有相关 API 明确返回不可用。它满足“不猜测权限、不设计提权、不干扰现有 Docker 客户端”的约束，但**不满足最终验收标准中的真实连接与握手流量要求**。恢复网络控制开发的前置条件是飞牛官方给出受支持的能力声明或替代机制。
