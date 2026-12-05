# 配置说明

## 支持的 .conf 字段

导入使用标准 wg-quick `.conf` 文本，只解析以下结构化字段：

### [Interface]

| 字段 | 要求 |
| --- | --- |
| `PrivateKey` | 必填，32 字节 Base64 |
| `Address` | 必填，至少一个合法 CIDR，可逗号分隔或重复多行 |
| `DNS` | 可选，IP 或 CIDR 形式 |
| `MTU` | 可选，1280–9000，默认 1420 |
| `PersistentKeepalive` | 可选，0–65535 |
| `ListenPort` / `Table` / `FwMark` / `SaveConfig` | 仅解析忽略，不会应用 |

### [Peer]

| 字段 | 要求 |
| --- | --- |
| `PublicKey` | 必填，32 字节 Base64 |
| `PresharedKey` | 可选，32 字节 Base64 |
| `Endpoint` | 可选，`主机:端口`，端口 1–65535 |
| `AllowedIPs` | 必填，至少一个合法 CIDR |
| `PersistentKeepalive` | 可选，0–65535（当前版本只在配置中保存） |

## 明确拒绝

- `PreUp`、`PostUp`、`PreDown`、`PostDown` 以及任何未在白名单中的字段。
- Shell 元字符、命令替换、路径穿越形式的 Endpoint 或 ID。
- 非法 Base64 密钥长度、非法 CIDR、越界 MTU / Keepalive。

导入失败会返回具体行号与原因。配置内容不会被写入普通日志；密钥在 API 中只以指纹展示。

## 存储规则

- 配置保存在 `TRIM_PKGVAR` 下，文件权限 0600，目录 0700。
- 文件 ID 为 32 位十六进制随机数，不接受用户指定路径。
- 写入使用临时文件 + 原子重命名，避免半写入状态。
- 编辑配置时传空 `private_key` 表示保留原私钥。

## 分流路由

第一版只接受分流模式：路由来自各 Peer 的 `AllowedIPs`，作为“期望路由”展示，不会写入系统路由表，也不会修改默认网关。全局路由（`0.0.0.0/0`）虽可被解析并保存，但不会被执行。
