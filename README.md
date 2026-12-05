# FN-WireGuard Client

飞牛 fnOS x86_64 原生 FPK 应用项目，目标是提供独立的 WireGuard 客户端管理面板（默认接口 `wg-fn`），不管理用户已有的 `linuxserver/wireguard` Docker 容器。

## 当前状态（重要）

**网络控制功能未启用。** 2026-12-05 对 fnOS 官方开发者文档的调查表明：官方 FPK 权限模型只有 `run-as=package|root`、`join-groups`、`username/groupname` 和 `data-share` / `usr-local-linker` / `docker-project` 资源声明，没有受支持的 `CAP_NET_ADMIN`、特权 Helper、宿主网络命名空间或 WireGuard 接口控制能力；FAQ 明确长期以 root 运行的 Web 服务不能上架。

依据任务书的第一阶段闸门，本项目**没有实现连接、断开、重连或路由写入**，也没有设计任何提权方式。所有相关 API 返回 `501 NETWORK_CONTROL_UNAVAILABLE`。

- 权限调查全文：[`docs/permissions.md`](docs/permissions.md)
- 官方能力申请草案：[`docs/official-capability-request.md`](docs/official-capability-request.md)
- 当前路线：等待官方答复；收到官方依据后才恢复网络控制开发。

## 已实现（不依赖特权）

- 官方 fnpack 1.3.4 生成的 FPK 目录结构与 9 个生命周期脚本。
- Go 后端：统一网关 Unix Socket、管理员身份校验、CSRF、1 MiB 请求体限制、超时、结构化脱敏日志。
- WireGuard 配置解析：字段校验、密钥格式、Endpoint / CIDR / MTU / Keepalive 范围校验、**拒绝命令钩子**。
- 配置管理：导入、新建、编辑、删除、多配置、当前配置选择；私钥 0600 存储且 API 不回显。
- React + TypeScript + Vite 中文响应式控制面板：仪表盘、配置管理、Peer 管理、网络路由、日志中心、系统诊断、应用设置。
- 只读环境诊断、状态分区展示（接口创建 / Peer 握手 / 流量 / 路由可达分别判定）。
- 自动化测试、构建脚本、SHA256 产物。

## 明确未实现

- 创建/删除 `wg-fn` 接口、连接/断开/重连、系统路由写入、真实握手与流量统计、开机自动连接的实际执行、连接失败恢复、特权 Helper。
- 因此**不能声称该 FPK 已通过最终验收**，也尚未在真实 fnOS 设备上验证。

## 构建

前置条件：Node.js 22、npm、官方 `fnpack.exe`（从 https://developer.fnnas.com/docs/cli/fnpack 下载后放到仓库根目录）、Go 1.23.12（放到 `tools/go`，或自行修改 `build.sh` 中的 `GO` 路径）。`fnpack.exe` 与工具链不纳入 Git。

```bash
bash build.sh
```

产物：

- `dist/fn-wireguard-client-x86_64.fpk`
- `dist/fn-wireguard-client-x86_64.fpk.sha256`

`--nosign` 构建的未签名包仅用于本地调试，不能上架；正式发布需先导入开发者证书。

运行测试：

```bash
cd backend && ../tools/go/bin/go test ./...
```

## 目录结构

```text
.
├── backend/                     Go 后端源码与测试
├── frontend/                    React + Vite 前端
├── fn-wireguard-client/         官方 fnpack FPK 项目目录
│   ├── app/server/              linux/amd64 后端二进制
│   ├── app/ui/                  前端产物 + 网关入口配置
│   ├── cmd/                     官方 9 个生命周期脚本
│   ├── config/                  privilege / resource
│   ├── manifest
│   └── wizard/
├── docs/                        权限调查、安装、排障、安全、测试报告
├── build.sh / Makefile          构建入口
└── dist/                        最终产物
```

## 安全边界

- 不以 root 运行 Web 服务；只使用官方 `run-as=package`。
- 没有 Shell API、任意文件读写 API、`sudo NOPASSWD: ALL`、`ip route flush`。
- 配置文件 0600，配置目录 0700；日志与 API 响应脱敏。
- 只处理本应用数据目录内的 ID，拒绝路径穿越。
- 不触碰 Docker 网络、fnOS 管理网卡、用户现有 WireGuard 配置。

详见 [`docs/security.md`](docs/security.md)。
