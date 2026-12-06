#!/usr/bin/env bash
set -euo pipefail

PKG_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(dirname "${PKG_DIR}")"
FNPACK="${ROOT}/fnpack.exe"
DIST="${ROOT}/dist"

SIGNED_FPK="${PKG_DIR}/com.ahlson.wg-easy.fpk"
OUTPUT_NAME="wg-easy-1.0.3-x86_64.fpk"

echo "[1/4] 校验 manifest 与 JSON"
grep -Eq '^appname[[:space:]]*=[[:space:]]*com\.ahlson\.wg-easy' "${PKG_DIR}/manifest"
grep -Eq '^version[[:space:]]*=[[:space:]]*1\.0\.3' "${PKG_DIR}/manifest"
python3 - <<'PY'
import json
base = r"D:/ahlson/fn-wireguard/wg-easy"
for f in ["app/ui/config", "config/privilege", "config/resource", "wizard/install", "wizard/config", "wizard/uninstall"]:
    with open(f"{base}/{f}", encoding="utf-8") as fp:
        json.load(fp)
print("JSON 校验通过")
PY

echo "[2/4] 使用开发者证书签名构建"
cd "${PKG_DIR}"
"${FNPACK}" build \
  --key "C:/Users/admin/fnos-dev/developer.key" \
  --cert "C:/Users/admin/fnos-dev/developer.crt"

echo "[3/4] 按 名称-版本-架构 命名并生成 SHA256"
mkdir -p "${DIST}"
cp -f "${SIGNED_FPK}" "${DIST}/${OUTPUT_NAME}"
cd "${DIST}"
sha256sum "${OUTPUT_NAME}" > "${OUTPUT_NAME}.sha256"

echo "[4/4] 构建完成"
cat "${OUTPUT_NAME}.sha256"
ls -lh "${OUTPUT_NAME}"
