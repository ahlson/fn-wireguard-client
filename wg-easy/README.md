# WireGuard服务端（wg-easy Docker 应用）

将开源项目 [wg-easy](https://github.com/wg-easy/wg-easy) 封装为飞牛 fnOS 的 Docker 应用，通过 Docker Compose 交付。提供中文 Web 面板，可一键创建/删除客户端、下载配置与二维码、查看在线状态与流量。

## 安装

1. 下载 `wg-easy-1.0.0-x86_64.fpk`（已用开发者证书签名；包内注册包名为 `com.ahlson.wg-easy`）。
2. 在飞牛 fnOS 应用中心选择「手动安装」上传。
3. 安装向导填写：
   - **公网地址**：客户端连接用的 IP 或域名；仅局域网使用可填本机局域网 IP。
   - **WireGuard UDP 端口**：默认 `51820`。
   - **Web 管理密码**：至少 8 位，管理账号固定为 `admin`。
4. 安装完成后从桌面入口打开面板，用 `admin` + 设置的密码登录。

> 需要在路由器/防火墙放行所填的 UDP 端口，否则客户端无法握手。

## 端口

| 端口 | 协议 | 用途 |
| --- | --- | --- |
| 51821 | TCP | Web 管理面板（对应 `manifest.service_port`） |
| 51820 | UDP | WireGuard 隧道（可在向导中修改） |

## 数据存储

WireGuard 的配置与密钥保存在应用数据目录 `${TRIM_PKGVAR}/wireguard`，升级应用不会丢失。卸载应用时该目录由 fnOS 按应用数据策略处理，请提前备份。

## 修改配置

在应用中心打开本应用的「设置」，可修改公网地址、UDP 端口与管理密码。修改后应用会重启：

- 修改公网地址/端口后，已生成的客户端配置不会自动更新，需要重新下载客户端配置。
- 管理密码通过环境变量注入，修改后重启生效；不建议在 Web 面板内单独改密码，重启后会被向导中的值覆盖。

## 已验证 / 注意事项

- 镜像：`ghcr.io/wg-easy/wg-easy:15`，支持 x86_64 与 ARM64（`platform=all`）。
- 容器需要 `NET_ADMIN` 与 `SYS_MODULE` 能力，并挂载 `/lib/modules`（只读）以加载 WireGuard 内核模块。
- 仅启用 IPv4（`DISABLE_IPV6=true`），避免部分 NAS 环境 IPv6 不可用导致启动失败。
- Web 面板通过 HTTP 访问，已设置 `INSECURE=true` 以允许 Cookie；如需公网访问，建议配合反向代理与 HTTPS。
- 本项目为第三方开源项目的封装，源代码与版权归 wg-easy 作者所有（AGPL-3.0）。

## 构建

```bash
cd wg-easy
bash build.sh        # 使用开发者证书签名，输出到 ../dist/wg-easy-1.0.0-x86_64.fpk 并生成 SHA256
```

签名证书：`C:/Users/admin/fnos-dev/developer.key` + `developer.crt`（与客户端发布包同一套）。包内注册包名为 `com.ahlson.wg-easy`，文件名按「名称-版本-架构」格式命名。

产物：`dist/wg-easy-1.0.0-x86_64.fpk` 及同名 `.sha256`。
SHA256：`20626628c9c0cdddcb32e478ee9c0143885e4886ca8f85ac33394556725f521a`
