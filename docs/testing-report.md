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

- `dist/fn-wireguard-client-x86_64.fpk`（2.5 MB）
- SHA256：`7bff51e751ecbddad30fa4513922ef40b44136a037b8228b1b328429b63ec52a`

> `--nosign` 包仅用于本地调试，不能上架。

## 三、真机验证（未执行）

以下项目**没有在真实 fnOS 设备上验证**，因此本文不声称 FPK 已可用：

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
