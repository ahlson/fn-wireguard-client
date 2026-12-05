# FN-WireGuard Client — fnOS 官方权限调查报告

> 调查日期：2026-12-05
> 调查范围：飞牛应用开放平台官方开发者文档（机器可读全文 `llms-full.txt`，抓取时间 2026-12-05）
> 官方来源：
> - https://developer.fnnas.com/llms.txt
> - https://developer.fnnas.com/llms-full.txt
> - https://developer.fnnas.com/docs/core-concepts/privilege
> - https://developer.fnnas.com/docs/core-concepts/resource
> - https://developer.fnnas.com/docs/core-concepts/framework
> - https://developer.fnnas.com/docs/core-concepts/manifest
> - https://developer.fnnas.com/docs/core-concepts/gateway-registration
> - https://developer.fnnas.com/docs/cli/fnpack
> - https://developer.fnnas.com/docs/faq
>
> 本地证据副本：`docs/research/llms.txt`、`docs/research/llms-full.txt`（未经改写的官方全文）。
>
> **结论摘要：官方文档中不存在可验证的、受支持的宿主机 WireGuard 接口创建方案。依据任务书最高优先级约束第 12 条与第一阶段闸门要求，网络控制功能开发在此停止。本文不包含任何自行设计的提权方式。**

---

## 一、官方事实基线（仅引用文档，不推断）

### 1.1 `config/privilege` 的官方字段

官方文档「应用权限」页给出的完整模型为：

```json
{
  "defaults": { "run-as": "package" },
  "username": "myapp_user",
  "groupname": "myapp_group",
  "join-groups": ["required_system_group"]
}
```

- `run-as`：仅见 `package`（专用应用用户）与 `root` 两种取值。
- `username` / `groupname`：专用用户与用户组，省略时由系统按 `manifest.appname` 生成。
- `join-groups`：加入系统用户组以访问设备文件等组权限资源（文档示例为 `video`、`render`）。
- 文档原文："`run-as=package` 时，应用进程会以专用应用用户运行。默认情况下，这可以将应用与系统级权限隔离。"
- 文档原文："只有生命周期脚本确实需要执行特权准备任务时，才使用 Root 模式……长期运行并对外提供访问的进程，应尽可能以非 root 用户运行。"
- FAQ 原文："配置 `run-as=root`，或 Web 服务、后台监听进程长期以 root 运行的应用不能上架。"

**全文未出现**：`capabilities`、`CAP_NET_ADMIN`、`NET_ADMIN`、`setcap`、`ambient caps`、`privileged helper`、`seccomp`、`apparmor` 等字段或机制。

### 1.2 `config/resource` 的官方字段

官方文档「应用资源」页声明的资源类型只有三类：

| 类型 | 官方用途 |
| --- | --- |
| `data-share` | 声明可在文件管理器访问的共享目录，系统自动创建并授予 ACL |
| `usr-local-linker` | 把 bin/lib/etc 链接到 `/usr/local/{bin,lib,etc}` |
| `docker-project` | 声明 Docker Compose 项目（`name` + 相对 `app` 的 `path`） |

**全文未出现**：网络能力声明、TUN 设备声明、内核模块声明、host network 声明、端口转发能力声明。

### 1.3 生命周期与运行控制（官方）

`cmd/` 下脚本：`install_init`、`install_callback`、`main`、`upgrade_init`、`upgrade_callback`、`uninstall_init`、`uninstall_callback`、`config_init`、`config_callback`。

- `main` 处理 `start` / `stop` / `status`；退出码 `0` = 成功/运行中，`1` = 失败，`3` = 未运行。
- 文档要求："脚本应尽量具备可重复执行能力。"
- 升级前 fnOS 可能停止应用，升级后重新启动。
- 失败信息应写入 `TRIM_TEMP_LOGFILE`，且"用户提示中不要包含密码、令牌等敏感信息"。

### 1.4 服务用户、端口与网关（官方）

- 默认以专用包用户运行；`TRIM_USERNAME` / `TRIM_RUN_USERNAME` 区分应用用户与脚本执行用户。
- `manifest.service_port` + `checkport`（默认 `true`）用于启动前端口检查；`checkport=false` 可省略端口。
- 统一网关：`app/ui/config` 中 `gatewayPrefix=/app/{appname}` + `gatewaySocket=app.sock`，服务监听 `${TRIM_APPDEST}/app.sock`；网关校验 NAS 登录后转发 `X-Trim-Userid`、`X-Trim-Isadmin`、`X-Trim-Username` Header。
- 文档原文："网关校验登录状态，不负责业务权限。应用仍应执行以下规则……管理接口需要管理员身份。"

### 1.5 数据持久化（官方）

`TRIM_APPDEST`（target，安装包）、`TRIM_PKGETC`（etc，配置）、`TRIM_PKGVAR`（var，重启后保留的运行数据）、`TRIM_PKGTMP`（tmp）、`TRIM_PKGHOME`（home）、`TRIM_PKGMETA`（meta）、`TRIM_APPDEST_VOL`。

### 1.6 工具链（官方）

- `fnpack` 官方版本 1.3.4（2026-12-03 更新）；Windows x86 下载地址 `https://static2.fnnas.com/fnpack/fnpack-1.3.4-windows-amd64`。
- `fnpack create <appname>`、`fnpack create <appname> --without-ui true`、`fnpack build [--directory] [--key --cert] [--nosign]`。
- 打包校验：`manifest`、`config/privilege`、`config/resource`、`ICON.PNG`、`ICON_256.PNG`、`app/`、`cmd/`、`wizard/`、`app/{desktop_uidir}/` 必须存在；`--nosign` 包不能上架。
- `manifest.platform` 取 `x86` / `arm` / `all`；原 `arch` 字段已废弃。fnpack 无平台参数，平台由 manifest 决定。

---

## 二、七个必答问题的明确回答

### 问题 1：FPK 普通应用是否能创建宿主机 WireGuard 接口？

**答：官方不支持，无法验证。**

- `run-as=package` 的专用用户没有任何官方声明的网络管理能力；官方权限模型没有可授予 `CAP_NET_ADMIN` 的字段。
- 创建 Linux WireGuard 接口需要 `CAP_NET_ADMIN`（`ip link add`/`wg set`/路由写入）以及 `/dev/net/tun` 访问；官方权限文档既未列出能力声明，也未列出 TUN 设备资源声明。
- 官方 `docker-project` 资源可以运行容器，但那属于容器网络，不是"宿主机 `wg-fn` 接口"，且任务书明确"不默认依赖 Docker"。
- 因此：**不能依据官方支持能力实现宿主机接口创建**。

### 问题 2：是否可以安全使用 CAP_NET_ADMIN？

**答：官方文档未提供任何可声明 `CAP_NET_ADMIN` 的字段或等价机制，不能认定"安全可用"。**

- 全文检索 `CAP_NET_ADMIN` / `capabilit` / `setcap`：仅在 GPU 示例中出现"权限"泛称，无能力声明。
- `join-groups` 只解决设备文件组权限（如 `/dev/dri`），不是内核能力。
- 通过 root 生命周期脚本对二进制执行 `setcap` 属于**自行设计的提权方式**，任务书明确禁止，本文不采用、不建议、不实现。

### 问题 3：是否支持独立特权 Helper？

**答：官方文档没有"特权 Helper"这一机制。**

- 文档只说明：Root 模式下生命周期脚本可执行特权准备任务，并可用 `runuser` 把**长期运行服务**切换到包用户。
- 这不等同于"受支持的、长期驻留的、经限权的 root helper"。把 root 常驻进程通过 Unix Socket 暴露给 Web 层，是与官方建议（"避免让长期运行或面向用户访问的进程使用 Root 模式"）相反的设计，且 FAQ 明确此类应用不能上架。
- 因此：**没有官方支持的 Helper 契约可依据**，不能声称其安全或可发布。

### 问题 4：是否能使用宿主机网络命名空间？

**答：文档未定义"网络命名空间"字段；原生（非 Docker）应用按目录模型直接运行在 fnOS 宿主上，但没有可验证的网络配置权限。**

- 推断依据（非官方原文）：原生应用以包用户运行在 `/var/apps/{appname}`，未声明容器隔离；Docker 需要显式 `docker-project` 资源。
- 可确认的事实：应用若无 `CAP_NET_ADMIN`，即使在宿主网络命名空间中，也无法创建接口、配置地址或写入路由。
- 因此：**"在宿主命名空间中运行"不等于"能控制宿主网络"**。

### 问题 5：fnOS 是否存在 WireGuard 内核模块？

**答：官方开发者文档未说明，无法在本开发机上确认，必须在真实 fnOS 设备上实测。**

- 官方全文检索 `wireguard`、`内核模块`、`modinfo`：无相关声明（仅有通用环境变量 `TRIM_KERNEL_VERSION`）。
- 通用 Linux 事实：WireGuard 自内核 5.6 起进入主线；但这不能证明某台 fnOS 设备的具体内核配置启用了 `CONFIG_WIREGUARD=m/y`。
- 社区资料显示部分 fnOS 方案需要自行安装 `wireguard-tools`，但社区资料不是官方依据，不能作为本项目权限决策基础。

### 问题 6：是否需要自行提供 wireguard-tools？

**答：官方开发者文档未声明系统预装 `wg` / `wg-quick` / `iproute2`，因此不能假设存在。**

- 官方 Native 应用案例通过 `install_dep_apps=nodejs_v22` 安装运行时；说明依赖需用官方依赖机制声明。
- 官方依赖文档只描述运行时/应用依赖，**没有** wireguard-tools 的官方依赖包名或声明。
- 即使自带静态二进制，执行 `wg set` / `ip link add` 仍需 `CAP_NET_ADMIN`；"工具"问题在权限问题之后，不是当前阻塞点。

### 问题 7：应用升级和卸载如何安全清理网络接口？

**答：生命周期钩子存在且要求幂等；但"清理宿主机接口"所需的权限没有官方支持，无法给出可验证的安全清理实现。**

- 官方提供 `upgrade_init` / `upgrade_callback` / `uninstall_init` / `uninstall_callback`，并说明升级前后 fnOS 可能停止/启动应用，脚本应可重复执行。
- 若没有受支持的特权通道，这些脚本只能清理**应用自身目录内的状态文件**，不能删除宿主 `wg-fn` 接口或路由。
- 任何"用 root 生命周期脚本直接 `ip link del wg-fn`"的实现，都落入未经验证的提权设计，任务书禁止。
- 因此：**只能做应用侧状态清理；宿主网络清理须等待官方能力或人工运维**。

---

## 三、闸门判定

| 判定项 | 结果 |
| --- | --- |
| 找到官方支持的宿主接口创建能力 | ❌ 否 |
| 找到官方支持的 CAP_NET_ADMIN 声明 | ❌ 否 |
| 找到官方支持的特权 Helper 契约 | ❌ 否 |
| 找到官方支持的 host network 网络配置权限 | ❌ 否 |
| 可在真实 fnOS 上验证上述能力 | ❌ 当前无设备 |

**依据任务书第一阶段要求："如果无法找到安全、受支持的权限实现，停止网络控制功能开发，先输出调查结果和可行替代方案。禁止自行设计未经验证的提权方式。"**

**执行决定：停止 connect / disconnect / reconnect / 路由管理 / Helper 等一切网络控制代码的开发。**

---

## 四、可行替代方案（供用户决策，不在本阶段实现）

### 方案 A：向飞牛官方申请受支持的能力声明（推荐用于满足原始验收标准）

- 通过开发者中心/官方论坛提出明确需求：`config/privilege` 增加受控的 `capabilities` 或 `privileged-helper` 声明，限定接口名 `wg-fn`、限定路由操作、不允许任意命令。
- 获得官方文档或官方书面确认后，再按官方模板实现 Helper。
- 优点：唯一可能满足"原生 FPK + 宿主 wg-fn + 可上架 + 安全"的路径。
- 缺点：依赖官方排期，时间不可控。

### 方案 B：改为 Docker 隔离容器方案（可工程落地，但偏离原始架构）

- 使用官方 `config/resource` 的 `docker-project` 声明一个**全新的、独立的** WireGuard 客户端容器（例如基于 Alpine + wireguard-tools）。
- 容器需 `cap_add: NET_ADMIN` 与 `/dev/net/tun`；接口存在于容器网络命名空间，**不是宿主机 `wg-fn`**。
- 不接触用户现有的 `linuxserver/wireguard` 容器；独立目录、独立 compose 项目名、独立密钥。
- 优点：完全在 FPK 官方已声明的资源模型内，可打包、可安装、可验证。
- 缺点：不满足"宿主机 wg-fn 接口"验收项；分流路由需容器内策略路由，且需要用户对容器网络有基本认知。

### 方案 C：只读/配置管理版本（安全但功能受限）

- 仅实现配置导入校验、私钥脱敏存储、多配置管理、状态/日志/诊断页面（读取允许访问的信息）、统一网关鉴权与中文控制面板。
- 不提供连接/断开/路由写入；界面明确显示"网络控制不可用：等待官方权限支持"。
- 优点：零提权风险、可完成 FPK 打包、可上架审核风险最低。
- 缺点：无法满足最终验收标准中的"连接真实 VPN 并查看握手/流量"。

### 方案 D：用户自行完成一次性特权准备（需用户明确授权，本项目不设计）

- 由 NAS 管理员在自己的会话中以 root 完成必要准备（例如自行创建接口/授权），应用只用普通用户读取状态。
- 本项目**不提供**任何提权脚本、sudoers 配置、setcap 命令或"一键授权"流程；这属于用户自身运维行为，不属于应用权限设计。
- 优点：不违反应用侧最小权限。
- 缺点：不可视为"应用可安装即可用"，不通过最终验收。

---

## 五、真机验证清单（只读，不修改系统）

以下检查供用户在真实 fnOS 上执行，用实际结果替换本文中的"未知"。**这些命令仅读取信息，不会创建接口或改路由。**

```bash
# 1. 内核是否具备 WireGuard
modinfo wireguard 2>&1 | head -20
grep -E '^wireguard' /proc/modules || true
uname -r

# 2. 用户态工具是否存在
command -v wg || echo "wg: missing"
command -v wg-quick || echo "wg-quick: missing"
ip -V 2>&1 || echo "ip: missing"

# 3. TUN 设备与当前能力
ls -l /dev/net/tun 2>&1
grep -E '^Cap(Prm|Eff|Bnd):' /proc/self/status
id

# 4. 现有接口与路由（确认不触碰 Docker/fnOS 管理网络）
ip -brief address show
ip route show

# 5. FPK 运行用户（安装测试版后）
# 在应用生命周期脚本中读取 TRIM_RUN_USERNAME / TRIM_USERNAME 并写入诊断日志
```

**未完成真机验证前，不得声称 FPK 已可用。**

---

## 六、文档一致性说明

- 本报告中的字段、命令、路径均来自官方 `llms-full.txt` 或官方 fnpack 实际 `--help` 输出；未使用第三方仓库的字段作为依据。
- 社区项目（如 fn-wireguard 类工具）仅作为"有人用其他方式做过"的背景信息，**未**作为权限设计依据；其是否合规、是否安全、是否可上架均不在本文结论内。
- 后续若官方补充能力声明，应更新本报告并重新执行闸门判定，再决定是否恢复网络控制开发。

---

## 七、后续决策记录

| 日期 | 决策 | 影响 |
| --- | --- | --- |
| 2026-12-05 | 用户选择路线 A：先向飞牛官方申请受支持的能力声明 | 网络控制代码继续停止；仅实现不依赖特权的基础部分；申请材料见 `docs/official-capability-request.md`（草稿，尚未提交）。 |

**当前状态：等待官方答复。任何连接、断开、路由写入功能均未实现，也未以"可用"名义交付。**
