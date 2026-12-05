# 向飞牛官方申请 FPK 受限网络能力（草案）

> **状态：草稿，尚未提交。**
> 本文列出的字段与机制是**向官方申请新增的能力**，当前官方 FPK 规范中不存在。
> 严禁把这些字段写进 manifest / privilege / resource，或据此实现网络控制代码。
> 依据：`docs/permissions.md` 的闸门判定，以及用户 2026-12-05 选择的路线 A。

---

## 1. 申请目标

为 `WireGuard客户端`（注册包名为 `com.ahlson.wireguard.client`，网关路径为 `/app/com-ahlson-wireguard-client`）取得一种**官方支持、可审核、最小权限**的方式，使原生 FPK 应用能够在飞牛 fnOS x86_64 宿主机上管理**一个专属的 WireGuard 客户端接口**，默认接口名 `wg-fn`。

明确排除：

- 不管理、不读取、不修改用户已有的 `linuxserver/wireguard` Docker 容器及其密钥/配置。
- 不修改 NAS 默认网关；第一版只做分流路由。
- 不提供任意 Shell 执行接口，不使用 `sudo NOPASSWD: ALL`，不关闭 fnOS 安全机制。
- 不把私钥、完整配置或认证令牌写入普通日志。

---

## 2. 为什么必须申请新能力

依据 2026-12-05 对官方 `llms-full.txt` 的核对：

- `config/privilege` 仅定义 `defaults.run-as`（`package` / `root`）、`username`、`groupname`、`join-groups`。
- `config/resource` 仅定义 `data-share`、`usr-local-linker`、`docker-project`。
- 官方 FAQ 明确：配置 `run-as=root`，或 Web 服务、后台监听进程长期以 root 运行的应用不能上架。
- 官方文档未提供 `CAP_NET_ADMIN`、特权 Helper、宿主网络命名空间或 TUN 设备的声明方式。

创建 WireGuard 接口、设置地址与分流路由需要内核网络配置能力；在不新增受支持能力的前提下，无法同时满足"原生 FPK""宿主 wg-fn""可上架""最小权限"四项要求。

---

## 3. 申请内容（提案，需官方确认或替代）

### 3.1 方案一：受限 capabilities 声明

在 `config/privilege` 中新增受控能力字段，例如（名称与结构以官方最终回复为准）：

```json
{
  "defaults": { "run-as": "package" },
  "username": "fn_wireguard_client",
  "groupname": "fn_wireguard_client",
  "capabilities": ["NET_ADMIN"]
}
```

配套平台约束建议：

- 能力仅授予应用自己声明的 Helper 可执行文件，不授予 Web 服务进程与生命周期脚本。
- 平台限制接口名前缀、路由目标和设备访问范围，或提供可审计的能力使用日志。

### 3.2 方案二：官方特权 Helper 契约（更推荐）

由平台提供一种受支持的机制，例如：

```json
{
  "privileged-helper": {
    "binary": "bin/fnwg-helper",
    "socket": "fnwg-helper.sock",
    "operations": ["wg-up", "wg-down", "route-add", "route-del", "status"]
  }
}
```

平台负责：

- 以最小权限启动 Helper，Web 进程仍以 `package` 用户运行。
- 校验 Unix Socket 对端凭据（UID/GID），Socket 权限 0600，目录 0700。
- 只接受结构化 JSON 请求与预定义操作，不接受命令字符串、环境变量或任意文件路径。
- 提供官方升级/卸载清理语义，确保仅清理本应用创建的接口与路由。

### 3.3 需要官方明确回答的问题

1. fnOS 目标版本的内核是否默认包含 `CONFIG_WIREGUARD`？是否可公开查询方式？
2. 系统是否预装 `wireguard-tools` / `iproute2`？若否，官方推荐如何声明依赖？
3. 是否存在官方审核可接受的受限网络能力方案？若不存在，是否有白名单/合作开发者通道？
4. 升级与卸载时，平台是否提供带 owner 标识的接口/路由清理钩子？
5. 统一网关模式下，管理接口是否仍需在 manifest 声明 `service_port`？当前文档示例显示不需要，请确认。
6. `os_min_version` 使用官方 Native 示例中的 `1.1.3100` 是否满足统一网关国内版要求？

---

## 4. 应用侧安全承诺（写入实现，不依赖提权）

若官方授予上述任一能力，应用侧仍将遵守：

- Web API 以 `package` 用户运行；所有修改操作要求管理员身份（`X-Trim-Isadmin=true`）与 CSRF Token。
- Helper 对接口名（仅 `wg-fn`）、地址、CIDR、Endpoint、端口、MTU、Keepalive 做严格白名单与范围校验。
- 拒绝 `PreUp` / `PostUp` / `PreDown` / `PostDown` 等命令钩子；配置解析只读取结构化字段。
- 私钥文件 0600，目录 0700；API 响应与日志只返回脱敏指纹。
- 请求体大小限制、超时、结构化 JSON 日志、路径规范化与符号链接检查。
- 连接失败按逆序回滚；只删除带本应用 owner 标记的接口与路由；不执行 `ip route flush`。
- 启动、停止、升级、卸载脚本幂等；异常退出后按状态文件恢复。

---

## 5. 建议提交渠道（需人工确认）

- 开发者中心：https://developer.fnnas.com/console
- 官方文档页反馈入口：https://developer.fnnas.com/docs/core-concepts/privilege
- 飞牛社区开发者板块：https://club.fnnas.com/

> 上述渠道来自官网站点导航与社区公开信息；提交前请确认账号权限与当前有效入口。

---

## 6. 可直接粘贴的申请正文（草稿）

```text
标题：申请 FPK 受限网络能力声明，用于原生 WireGuard 客户端（WireGuard客户端）

您好。我们正在开发一款原生 fnOS FPK 应用 WireGuard客户端，目标是让用户在浏览器控制面板中导入自己的 WireGuard .conf，由应用独立创建宿主机客户端接口 wg-fn，进行分流路由连接与状态查看。应用不会管理用户已有的 linuxserver/wireguard Docker 容器，不会读取其密钥或配置，不会修改默认网关，也不会提供 Shell 执行能力。

根据当前开发者文档，config/privilege 仅支持 run-as=package/root、username、groupname、join-groups；config/resource 仅支持 data-share、usr-local-linker、docker-project。文档没有提供 CAP_NET_ADMIN、特权 Helper 或 TUN 设备的声明方式；FAQ 也明确长期以 root 运行的 Web 服务不能上架。因此我们暂停了网络控制功能开发，没有采用任何未经验证的提权方式。

希望官方明确：
1. 是否有受支持、可审核的方式，让原生 FPK 应用以最小权限管理一个专属 WireGuard 接口和分流路由？
2. 是否可提供受限 capabilities 声明，或官方特权 Helper 契约（结构化白名单操作 + Unix Socket 对端凭据校验）？
3. 目标 fnOS 内核是否默认包含 WireGuard 模块？wireguard-tools / iproute2 是否预装？若否，推荐如何声明依赖？
4. 升级与卸载时，平台是否提供仅清理本应用接口与路由的官方机制？
5. 统一网关模式下，service_port 与 os_min_version 的推荐写法是什么？

应用侧承诺：Web 进程以 package 用户运行；所有参数严格校验；拒绝配置中的命令钩子；私钥 0600 并在日志/API 中脱敏；只操作本应用专属接口与路由；不执行任意命令；不影响 Docker 网络、fnOS 管理网卡与现有 WireGuard 客户端。

在收到官方明确答复前，我们不会实现连接、断开或路由写入功能，以免交付未经验证的提权实现。感谢支持。
```

---

## 7. 状态更新记录

| 日期 | 状态 | 说明 |
| --- | --- | --- |
| 2026-12-05 | DRAFT | 完成调查，用户选择路线 A；尚未提交申请；网络控制代码保持停止状态。 |

收到官方答复后：
1. 将官方原文链接/回复摘要写入 `docs/permissions.md`；
2. 重新执行闸门判定；
3. 若通过，再按官方字段实现 Helper 与网络控制；
4. 若未通过，改走路线 B 或 C，并同步更新验收预期。
