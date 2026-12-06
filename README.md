# WireGuard客户端

在飞牛 fnOS 上用中文面板管理 WireGuard 加密隧道：导入配置、一键连接、实时查看状态，支持分流路由、开机自动连接与掉线自动重连。

**开源地址**：https://github.com/ahlson/fn-wireguard-client · 欢迎 Issue 反馈与 Star 支持。

> 需要一台已开启 WireGuard 的服务端并拿到标准 `.conf` 配置才能连接；本应用本身不提供服务端。仓库内的 [`wg-easy/`](wg-easy/) 目录提供基于 wg-easy 的飞牛 Docker 服务端应用。

## 主要功能

- **配置管理**：粘贴标准 WireGuard `.conf` 配置即可导入，支持多套配置切换。私钥仅保存在应用内部，不会显示在页面或写入日志。
- **一键连接**：选择配置后点击连接即可建立加密隧道，支持断开、重连与实时状态刷新。
- **状态一目了然**：分别显示接口、握手、流量、路由四项状态，并展示最新握手时间与实时收发流量。
- **分流路由**：仅为配置中指定的网段建立路由，不改动系统默认网关。
- **自动重连**：可开启开机自动连接与掉线自动重连，隧道意外断开后自动恢复。
- **Peer 与路由查看**：查看每个服务端的地址、握手状态与流量，以及当前生效的路由。
- **日志与诊断**：脱敏日志与一键环境检测，方便排查问题。
- **安全**：统一网关鉴权、管理员校验、CSRF 防护、请求大小限制；配置中的命令钩子不会被导入执行。

## 安装

1. 从社区发布页下载 `com.ahlson.wireguard.client.fpk`。
2. 在飞牛 fnOS 的应用中心选择"手动安装"，上传该 FPK。
3. 安装完成后打开应用，导入你的 WireGuard 配置即可使用。

详细步骤见 [`docs/install.md`](docs/install.md)。

## 快速上手

1. 打开应用，进入"配置管理"。
2. 点击"导入配置"，填写名称并粘贴 WireGuard `.conf` 内容。
3. 回到"仪表盘"，选择刚导入的配置，点击"连接"。
4. 状态显示"已连接"、握手时间开始更新，即可正常使用。

> 如果状态显示"已连接·待握手"，说明本机已发出握手请求但服务端尚未回应，请检查服务端是否在线、UDP 端口是否开放、公钥是否匹配。

## 设置说明

在"应用设置"中可配置：

- **路由模式**：分流路由（推荐）或仅连接不配置路由。
- **开机自动连接**：服务启动时自动连接上次使用的配置。
- **掉线自动重连**：运行中每 30 秒检测一次，隧道意外断开时自动重连。
- **日志级别**：按需调整。

## 常见问题

见 [`docs/troubleshooting.md`](docs/troubleshooting.md)。

## 开发者与审计文档

- [`docs/permissions.md`](docs/permissions.md)：权限模型与运行方式。
- [`docs/security.md`](docs/security.md)：安全设计与威胁防护。
- [`docs/configuration.md`](docs/configuration.md)：配置格式与字段说明。
- [`docs/testing-report.md`](docs/testing-report.md)：测试与验证记录。
- [`docs/developer-application.md`](docs/developer-application.md)：开发者申请说明。

## 构建

前置条件：Node.js 22、npm、官方 `fnpack.exe`（放在仓库根目录）、Go 1.23.12（放在 `tools/go`）。前端依赖需能访问 npm，Go 依赖通过 `GOPROXY=https://goproxy.cn,direct` 拉取。`fnpack.exe` 与工具链不纳入 Git。

```bash
bash build.sh
```

构建链：前端 → 后端(linux/amd64) → Helper(linux/amd64) → ELF 架构校验 → manifest/JSON 校验 → `fnpack build --nosign` → SHA256。

产物：

- `dist/com.ahlson.wireguard.client.fpk`
- `dist/com.ahlson.wireguard.client.fpk.sha256`

运行测试：

```bash
cd backend && ../tools/go/bin/go test ./...
```

## 目录结构

```text
.
├── backend/                     Go 后端源码与测试（非特权 Web API）
│   ├── helper_client.go         访问 root Helper 的 Unix Socket 客户端
│   └── auto_reconnect.go        自动连接/掉线恢复守护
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
├── wg-easy/                     wg-easy 服务端 Docker 应用（FPK v1.0.0）
│   ├── app/docker/              docker-compose.yaml（wg-easy:15）
│   ├── wizard/                  安装/配置向导：公网地址、UDP 端口、管理密码
│   └── manifest                 包名 com.ahlson.wg-easy，面板端口 51821
├── docs/                        权限说明、安装、排障、安全、测试报告、配置说明
├── build.sh / Makefile          构建入口
└── dist/                        最终产物
```

## 安全边界

- Web 服务不以 root 运行；root 仅用于受限 Helper 与生命周期脚本。
- 无 Shell API、无任意文件读写 API；Helper 只接受预定义 RPC，参数全部白名单校验。
- 配置文件权限 0600，配置目录 0700；日志与 API 响应脱敏；拒绝路径穿越与命令注入。
- 只清理本应用创建的路由，不影响系统默认网关与其他网络服务。

详见 [`docs/security.md`](docs/security.md)、[`docs/permissions.md`](docs/permissions.md)。
