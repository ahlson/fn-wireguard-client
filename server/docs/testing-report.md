# FN-WireGuard Server 测试报告

日期：2026-12-05
环境：构建机 Windows / Git Bash（Node 22、Go 1.23.12、fnpack 1.3.4）；真机 fnOS x86_64（内核 6.18.18.c1274-trim）。

## 一、自动化测试

### 后端（本机可运行）
命令：`cd server/backend && go test ./...`

结果：**全部通过**，覆盖：
- 服务端配置校验（私钥、端口、/24 网段、DNS、Endpoint、NAT 接口注入防护）
- 客户端配置生成（含服务端公钥、不泄露服务端私钥、Endpoint 必填）
- 客户端视图脱敏（不返回私钥 / PSK）
- 地址自动分配（10.100.0.2 起）
- 旧数据兼容（AllowedIPs 从默认路由修正为隧道地址）

### Helper（Linux 环境运行，netlink 依赖）
命令：交叉编译测试二进制后在真机执行。

结果：**全部通过**，覆盖：
- 服务端配置校验（含命令注入防护）
- Peer 校验（重复公钥、非法 CIDR、拒绝默认路由）
- 接口名白名单（拒绝 `;`、`$()`、`../` 等）

## 二、真机端到端验证

### 2.1 Helper 网络操作
- `/rpc/start`：成功创建 `wg-srv`，地址 `10.100.0.1/24`，端口 51840，Peer 正确加载。
- `/rpc/status`：正确返回接口/握手/流量/NAT/IP 转发状态。
- NAT：MASQUERADE 规则带 `fnwgsrv_nat` comment 标记；stop 后精确删除，不残留、不 flush 系统规则表。
- ip_forward：启动前已开启时，停止后保持开启（不误关系统已有设置）。
- `/rpc/stop`：精确删除 `wg-srv` 与标记 NAT 规则，不改其他接口/路由。

### 2.2 双进程 + REST API 端到端
- 系统信息、服务端配置读写、客户端创建/列表/删除、下载配置、启动/停止全部通过。
- CSRF 与管理员校验生效；API 响应不泄露私钥。
- 下载配置：`[Interface]`/`[Peer]` 完整，Endpoint 正确，客户端 AllowedIPs 为 `0.0.0.0/0, ::/0`。
- 旧数据兼容：历史客户端（AllowedIPs 为默认路由）不会导致 start 失败。

### 2.3 真实握手验证
- 服务端 `wg-srv` 端口 51850，客户端临时接口 `wg-testcli`（10.100.0.2/32）。
- 客户端 `ping 10.100.0.1`：3/3 通，0% 丢包。
- 服务端状态：`any_handshake=true`，peer `has_handshake=true`，tx=92 / rx=180 字节。

## 三、构建验证
- React + TypeScript + Vite 构建通过。
- Go 后端 / Helper 交叉编译 linux/amd64，ELF 架构校验通过。
- manifest / JSON 配置校验通过。
- `fnpack build --nosign` 打包成功。

## 四、未覆盖范围
- NAS 重启后 `auto_start` 自动恢复（需真机重启验证）。
- 升级 / 卸载端到端流程。
- 长期稳定性与多客户端并发。
- IPv6 完整支持。
- 公网环境（端口映射、防火墙）的实际连通性。

## 五、产物
- `server/dist/fn-wireguard-server-x86_64.fpk`
- SHA256 见 `server/dist/fn-wireguard-server-x86_64.fpk.sha256`

> 当前为 `--nosign` 未签名包，适合社区手动安装；上架官方应用中心仍需签名与受控能力声明。
