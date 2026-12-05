# FN-WireGuard Server

在飞牛 fnOS 上运行的 WireGuard 服务端，通过中文网页面板管理客户端。是 [FN-WireGuard Client](../README.md) 的配套服务端，也可独立使用。

> 开源地址：https://github.com/ahlson/fn-wireguard-client

## 功能

- **客户端管理**：创建、重命名、启用/禁用、删除客户端；自动生成密钥与隧道地址。
- **配置分享**：下载标准 `.conf` 配置，或扫码导入（手机 WireGuard App）。
- **实时状态**：查看在线客户端、握手状态、收发流量。
- **分流/全局**：客户端配置默认全部流量走隧道，也可按需指定网段。
- **NAT 转发**：客户端通过 NAS 访问外网，规则带标记、可精确清理。
- **开机自启**：可选服务启动时自动运行服务端。
- **安全**：私钥不回显、网关鉴权、CSRF 防护、参数白名单、无任意命令执行。

## 安装

1. 下载 `fn-wireguard-server-x86_64.fpk`。
2. 在 fnOS 应用中心选择“手动安装”，上传该 FPK。
3. 打开应用，进入“服务端设置”填写 **Endpoint**（公网地址:端口）。

## 快速上手

1. **配置公网访问**：在路由器把 UDP 端口（默认 51820）映射到 NAS，防火墙放行。
2. **填写 Endpoint**：服务端设置里填映射后的公网 IP/域名，如 `1.2.3.4:51820`。
3. **启动服务端**：总览页点“启动服务端”。
4. **添加客户端**：客户端管理页输入名称，点“添加”。
5. **下发配置**：点“下载配置”或“二维码”，导入到手机/电脑的 WireGuard 客户端即可连接。

## 与客户端共存

服务端使用独立接口 `wg-srv` 和网段 `10.100.0.0/24`，客户端使用 `wg-fn`，两者互不干扰，可在同一台 NAS 上同时安装运行。

## 设置说明

| 设置项 | 说明 |
| --- | --- |
| Endpoint | 客户端连接用的公网地址:端口，必填 |
| 监听端口 | UDP 端口，默认 51820 |
| 隧道地址池 | 默认 10.100.0.1/24，客户端自动分配 |
| MTU | 默认 1420 |
| DNS | 下发给客户端的 DNS |
| NAT 转发 | 客户端经 NAS 上网，默认开启 |
| 开机自动运行 | 服务启动时自动启动服务端 |

修改端口或 NAT 设置后，需停止再启动服务端才会生效。

## 常见问题

见 [诊断页面](fn-wireguard-server/app/ui/index.html)（应用内）与 [测试报告](docs/testing-report.md)。

连不上的排查顺序：
1. 服务端是否“运行中”；
2. 路由器端口映射与防火墙是否放行 UDP 端口；
3. Endpoint 是否填公网地址而非内网地址；
4. 客户端配置是否从本应用下载。

## 技术架构

- **root Helper**：`helper/`，Go + wgctrl/netlink，管理 `wg-srv` 与 NAT，只监听受限 Unix Socket。
- **Web 后端**：`backend/`，Go REST API，非特权用户运行，通过 Socket 调用 Helper。
- **前端**：`frontend/`，React + TypeScript + Vite 中文面板。
- **FPK 项目**：`fn-wireguard-server/`，含 manifest、权限配置、生命周期脚本。

双进程架构与 FN-WireGuard Client 一致：root 生命周期脚本 + runuser 降权 Web + root 受限 Helper。

## 构建

前置：Node.js 22、Go 1.23.12（放在 `tools/go`）、`fnpack.exe`（仓库根目录）。

```bash
cd server && bash build.sh
```

产物：`server/dist/fn-wireguard-server-x86_64.fpk` 及 SHA256。

## 安全边界

- Web 服务不以 root 运行；root 仅用于受限 Helper 与生命周期脚本。
- Helper 只接受预定义 RPC，接口名固定 `wg-srv`，参数全部白名单校验。
- 无 Shell API、无任意文件读写；NAT 操作只增删带标记的规则，不 flush 系统规则表。
- 私钥 0600 落盘，API 与日志脱敏；拒绝路径穿越与命令注入。
- 卸载时只清理本应用创建的接口、规则与进程，保留用户配置。
