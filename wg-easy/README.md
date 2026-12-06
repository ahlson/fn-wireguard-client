# WireGuard服务端（wg-easy Docker 应用）

将开源项目 [wg-easy](https://github.com/wg-easy/wg-easy) 封装为飞牛 fnOS 的 Docker 应用，通过 Docker Compose 交付。提供中文 Web 面板，可一键创建/删除客户端、下载配置与二维码、查看在线状态与流量。

## 安装

1. 下载 `wg-easy-1.0.3-x86_64.fpk`（已用开发者证书签名；包内注册包名为 `com.ahlson.wg-easy`）。
2. 在飞牛 fnOS 应用中心选择「手动安装」上传。
3. 安装向导填写：
   - **Docker 镜像源**：默认「国内加速」（DaoCloud 的 ghcr 加速，实测国内 20 秒左右拉完）；拉取失败时可切换「官方源」，或手动导入离线镜像后选「官方源」。
   - **公网地址**：客户端连接用的 IP 或域名；仅局域网使用可填本机局域网 IP。
   - **WireGuard UDP 端口**：默认 `51820`。
   - **Web 管理用户名**：默认 `admin`，可自行修改。
   - **Web 管理密码**：**至少 12 位**。wg-easy 登录接口强制要求密码 ≥12 位；向导已做同样校验，低于 12 位会在安装前被拦截。
4. 安装完成后从桌面入口打开面板，用向导中填写的用户名和密码登录。

> 若已安装旧版本并用少于 12 位的密码初始化过，登录会提示 `Invalid username or password`。解决：卸载应用时在卸载向导中打开「同时删除 WireGuard 数据」再重装，用 ≥12 位密码初始化。仅修改向导密码而不清数据目录无效，因为 wg-easy 只在首次启动时建号。

> 需要在路由器/防火墙放行所填的 UDP 端口，否则客户端无法握手。

## 端口

| 端口 | 协议 | 用途 |
| --- | --- | --- |
| 51821 | TCP | Web 管理面板（对应 `manifest.service_port`） |
| 51820 | UDP | WireGuard 隧道（可在向导中修改） |

## 数据存储

WireGuard 的配置与密钥保存在应用数据目录 `${TRIM_PKGVAR}/wireguard`，升级应用不会丢失。

卸载应用时会弹出卸载向导，可选择**是否同时删除 WireGuard 数据**（默认保留）。需要彻底重置（例如短密码无法登录）时选择「删除数据」；想保留配置以便下次装回则保持默认。数据删除由卸载脚本执行，不可恢复，请提前备份。

## 修改配置

在应用中心打开本应用的「设置」，可修改公网地址、UDP 端口与管理密码。修改后应用会重启：

- 修改公网地址/端口后，已生成的客户端配置不会自动更新，需要重新下载客户端配置。
- 管理密码通过环境变量注入，修改后重启生效；不建议在 Web 面板内单独改密码，重启后会被向导中的值覆盖。

## 已验证 / 注意事项

- 镜像：`ghcr.io/wg-easy/wg-easy:15`，支持 x86_64 与 ARM64（`platform=all`）。
- **镜像拉取**：默认走国内加速源 `ghcr.m.daocloud.io`（与官方 ghcr.io 的镜像 digest 完全一致），实测国内约 20 秒拉完 80MB，避免卡在安装界面。安装前会预检镜像，有权限时预拉取（最长 10 分钟），失败会把原因写进安装日志。若加速源失效，可在向导中切换到「官方源」；若设备完全无法拉取，可在能联网的机器上 `docker pull ghcr.io/wg-easy/wg-easy:15 && docker save ghcr.io/wg-easy/wg-easy:15 -o wg-easy.tar`，传到 NAS 后 `docker load -i wg-easy.tar`，并在向导中选「官方源」。仓库 `dist/` 下也提供了导好的 x86_64 离线镜像包。
- 容器需要 `NET_ADMIN` 与 `SYS_MODULE` 能力，并挂载 `/lib/modules`（只读）以加载 WireGuard 内核模块。
- 仅启用 IPv4（`DISABLE_IPV6=true`），避免部分 NAS 环境 IPv6 不可用导致启动失败。
- Web 面板通过 HTTP 访问，已设置 `INSECURE=true` 以允许 Cookie；如需公网访问，建议配合反向代理与 HTTPS。
- 手机端适配：入口声明了 `feature.app`，允许横竖屏自适应（`pageOrientation=auto`）并保留「请求桌面模式」切换，适配飞牛 App 的 WebUI 容器。
- 本项目为第三方开源项目的封装，源代码与版权归 wg-easy 作者所有（AGPL-3.0）。

## 构建

```bash
cd wg-easy
bash build.sh        # 使用开发者证书签名，输出到 ../dist/wg-easy-1.0.3-x86_64.fpk 并生成 SHA256
```

签名证书：`C:/Users/admin/fnos-dev/developer.key` + `developer.crt`（与客户端发布包同一套）。包内注册包名为 `com.ahlson.wg-easy`，文件名按「名称-版本-架构」格式命名。

产物：`dist/wg-easy-1.0.3-x86_64.fpk` 及同名 `.sha256`。
SHA256：`0778d7eeee8bfc5cf0e21662e4bb81d48b3bf266f6706f32d8aa2145bb62d7b2`

## 更新记录

- **1.0.3**：安装/配置向导新增「Docker 镜像源」选择，默认走 DaoCloud 国内加速源（实测约 20 秒拉完，digest 与官方一致），解决国内拉取 ghcr.io 超时卡住；可切换官方源或配合离线导入镜像。
- **1.0.2**：卸载时增加向导，用户可选择是否删除 WireGuard 数据，不再静默不清；应用中心「开发者」外链到 wg-easy 开源项目，「发布者」外链到 ahlson；安装前增加镜像预检与超时保护，拉取失败时给出明确提示和离线导入方法。
- **1.0.1**：安装/配置向导增加「Web 管理用户名」自定义字段；密码规则改为至少 12 位，与 wg-easy 登录要求一致，避免短密码导致无法登录；入口增加手机端 WebUI 容器适配。
- **1.0.0**：首版本。
