# FN-WireGuard Client

飞牛 fnOS x86_64 原生 FPK 应用：独立的 WireGuard 客户端管理面板（默认接口 `wg-fn`），不管理、不干扰用户已有的 `linuxserver/wireguard` Docker 容器。

## 当前状态

**网络控制功能已实现，并在真实 fnOS 设备上完成端到端验证**（2026-12-05）：可导入配置 → 创建 `wg-fn` → 连接 WireGuard → 真实握手 → 查看收发流量 → 访问目标网段 → 断开清理。验证细节见 [`docs/testing-report.md`](docs/testing-report.md)。

架构：`run-as=root` 生命周期脚本启动一个**受限 root Helper**（只监听 Unix Socket、只接受预定义操作、参数严格校验），Web 后端通过 `runuser` **降权到非特权包用户**运行。这符合官方"Root 生命周期脚本 + 降权启动服务"的支持模式（见 [`docs/permissions.md`](docs/permissions.md) 第八节）。

> 注意：因使用 `run-as=root`，按官方 FAQ 此类应用**不能上架应用中心**。当前 `--nosign` 产物是**本地手动安装/自用的调试包**，不是可上架版本。若需上架，须先向飞牛申请官方命名的受控能力/Helper 声明（草案见 [`docs/official-capability-request.md`](docs/official-capability-request.md)）。

## 功能

- 配置管理：导入 `.conf`、新建、编辑、删除、多配置；私钥 0600 存储、API 不回显、指纹展示。
- 严格校验：密钥/Endpoint/CIDR/MTU/Keepalive；**拒绝 PreUp/PostUp/PreDown/PostDown 命令钩子**；不把用户配置交给 Shell。
- 连接控制：连接（可选指定配置）、断开、重连；只创建 `wg-fn` 一个活动接口。
- 路由：仅分流模式，把 AllowedIPs 写入 `wg-fn` 路由；**不改默认网关**，不碰 Docker 网络。
- 状态：四态独立判断（接口创建 / Peer 握手 / 流量 / 路由可达），不把"接口存在"当作"连接成功"。
- 实时数据：从内核 WireGuard 读取最新握手时间、收发字节、Endpoint、Peer 状态。
- 自动恢复：开启"开机自动连接"后，后台每 30 秒检测握手，掉线自动重连。
- 中文响应式控制面板：仪表盘、配置管理、Peer、网络路由、日志、系统诊断、应用设置。
- 安全：统一网关鉴权、管理员校验、CSRF、1 MiB 请求限制、脱敏日志、路径穿越/命令注入防护、连接失败回滚。

## 构建

前置条件：Node.js 22、npm、官方 `fnpack.exe`（放到仓库根目录）、Go 1.23.12（放到 `tools/go`）。前端依赖需能访问 npm，Go 依赖通过 `GOPROXY=https://goproxy.cn,direct` 拉取。`fnpack.exe` 与工具链不纳入 Git。

```bash
bash build.sh
```

构建链：前端 → 后端(linux/amd64) → Helper(linux/amd64) → ELF 架构校验 → manifest/JSON 校验 → `fnpack build --nosign` → SHA256。

产物：

- `dist/fn-wireguard-client-x86_64.fpk`
- `dist/fn-wireguard-client-x86_64.fpk.sha256`

运行测试：

```bash
cd backend && ../tools/go/bin/go test ./...        # 后端单测
cd helper && GOOS=linux go test -c -o ../dist/helper.test .   # Helper 测试二进制，需在 Linux 运行
```

## 目录结构

```text
.
├── backend/                     Go 后端源码与测试（非特权 Web API）
│   ├── helper_client.go         访问 root Helper 的 Unix Socket 客户端
│   └── auto_reconnect.go        自动连接/失败恢复守护
├── helper/                      root 受限 Helper 源码与测试
│   ├── main.go                  Unix Socket RPC 服务
│   ├── network.go               wgctrl/netlink 网络操作
│   └── validate.go              参数白名单校验
├── frontend/                    React + Vite 中文前端
├── fn-wireguard-client/         官方 fnpack FPK 项目目录
│   ├── app/server/              fnwg-server + fnwg-helper 二进制
│   ├── app/ui/                  前端产物 + 网关入口配置
│   ├── cmd/main                 双进程启动（root Helper + 降权 Web）
│   ├── config/privilege         run-as=root
│   └── manifest / wizard / 图标
├── docs/                        权限调查、安装、排障、安全、测试报告、配置说明
├── build.sh / Makefile          构建入口
└── dist/                        最终产物
```

## 安全边界

- Web 服务**不**以 root 运行（root 仅用于受限 Helper 与生命周期脚本）。
- 无 Shell API、无任意文件读写 API、无 `sudo NOPASSWD: ALL`、无 `ip route flush`。
- Helper 只接受预定义 RPC；接口名硬编码 `wg-fn`；参数全部白名单校验。
- 只清理本应用创建的路由（`managed-routes.json`），不触碰 Docker、fnOS 管理网卡、现有 WireGuard 客户端。
- 配置文件 0600，配置目录 0700；日志与 API 响应脱敏；拒绝路径穿越与命令注入。

详见 [`docs/security.md`](docs/security.md)、[`docs/permissions.md`](docs/permissions.md)。

## 文档

- 安装：[`docs/install.md`](docs/install.md)
- 配置：[`docs/configuration.md`](docs/configuration.md)
- 安全：[`docs/security.md`](docs/security.md)
- 测试报告：[`docs/testing-report.md`](docs/testing-report.md)
- 故障排查：[`docs/troubleshooting.md`](docs/troubleshooting.md)
- 权限调查：[`docs/permissions.md`](docs/permissions.md)
