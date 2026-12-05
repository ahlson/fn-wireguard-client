# 安装说明

## 适用对象

- 飞牛 fnOS x86_64 设备。
- 通过应用中心“手动安装”本地 FPK 进行调试。
- 当前 FPK 是 **未签名调试包**（`fnpack build --nosign`），不能提交上架；设备安装时可能提示签名警告。

## 安装步骤

1. 在构建机执行 `bash build.sh`，取得 `dist/fn-wireguard-client-x86_64.fpk`。
2. 将 FPK 上传到 fnOS 设备。
3. 在应用中心选择“手动安装”，选择该 FPK。
4. 安装后在应用中心启动应用；`manifest` 中 `ctl_stop=true`，可正常启停。
5. 从应用卡片打开控制面板。应用使用统一网关，访问路径为 `/app/fn-wireguard-client`，不需要独立端口（`checkport=false`）。

## 安装后的行为

- `config/privilege` 为 `run-as=root`：生命周期脚本以 root 运行（官方文档 Root 模式）。
- `cmd/main` 以 root 启动一个受限 Helper（监听 `TRIM_PKGVAR/helper.sock`，`0660 root:fnwg_client`），并用 `runuser -u fnwg_client` 把 **Web 后端降权**到非特权包用户；Web 监听 `${TRIM_APPDEST}/app.sock`，由 fnOS 统一网关转发。
- 用户数据存放在 `TRIM_PKGVAR`（配置、密钥、日志、Helper 路由状态），安装包目录只放程序与前端资源。
- 导入配置后点击"连接"，Helper 会创建独立 `wg-fn` 接口、写入分流路由；"断开"精确清理本应用接口与路由。不修改默认网关，不触碰 Docker 网络与现有 WireGuard 客户端。
- 安装、升级、卸载脚本均幂等；卸载默认保留用户数据，但会安全断开隧道、清理 `wg-fn` 与自记录路由。

## 卸载

在应用中心停止并卸载。停止时 Helper 收到 SIGTERM 会清理 `wg-fn` 接口与本应用路由；卸载脚本只停止进程并保留配置/密钥数据目录。如需彻底删除用户数据，请在卸载后手动处理 `TRIM_PKGVAR` 对应目录（该操作由用户自行确认，应用不会自动执行）。

## 上架限制

当前包为 `--nosign` 未签名调试包，且使用 `run-as=root`——按官方 FAQ，此类应用**不能提交应用中心上架**，仅适合本地手动安装/自用。正式发布前需要：

1. 向飞牛申请官方命名的受控能力/Helper 声明（草案见 `docs/official-capability-request.md`），使上架合规；
2. 申请开发者证书并用 `fnpack build --key ... --cert ...` 签名；
3. 按开发者中心流程提交审核。

功能层面（安装、连接、握手、流量、路由、断开）已在真机验证通过；未在真机覆盖的项见 `docs/testing-report.md` 第五节。
