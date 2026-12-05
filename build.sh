#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PKG="${ROOT}/fn-wireguard-client"
DIST="${ROOT}/dist"
FNPACK="${ROOT}/fnpack.exe"
GO="${ROOT}/tools/go/bin/go"

echo "[1/10] 构建前端 (React + TypeScript + Vite)"
cd "${ROOT}/frontend"
npm ci --no-audit --no-fund
npm run build

echo "[2/10] 部署前端产物到 FPK 目录"
rm -rf "${PKG}/app/ui/assets" "${PKG}/app/ui/index.html"
cp -a "${ROOT}/frontend/dist/." "${PKG}/app/ui/"

echo "[3/10] 交叉编译 Go 后端 (linux/amd64)"
cd "${ROOT}/backend"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 "${GO}" build -trimpath -ldflags="-s -w" -o "${PKG}/app/server/fnwg-server" .
chmod 0755 "${PKG}/app/server/fnwg-server"
chmod 0755 "${PKG}"/cmd/*

echo "[4/10] 交叉编译 root Helper (linux/amd64)"
cd "${ROOT}/helper"
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOPROXY=https://goproxy.cn,direct "${GO}" build -trimpath -ldflags="-s -w" -o "${PKG}/app/server/fnwg-helper" .
chmod 0755 "${PKG}/app/server/fnwg-helper"

echo "[5/10] 校验 manifest"
for key in appname version display_name platform source maintainer os_min_version desktop_uidir desktop_applaunchname; do
  grep -Eq "^${key}[[:space:]]*=" "${PKG}/manifest" || { echo "manifest 缺少 ${key}"; exit 1; }
done

echo "[6/10] 校验权限与资源 JSON"
node -e "const fs=require('fs');for(const p of ['config/privilege','config/resource','app/ui/config']){JSON.parse(fs.readFileSync(process.argv[1]+'/'+p,'utf8'));}console.log('JSON 校验通过');" "${PKG}"

echo "[7/10] 检查二进制架构"
node -e "
const fs=require('fs');
const b=fs.readFileSync(process.argv[1]);
if(b[0]!==0x7f||b[1]!==0x45||b[2]!==0x4c||b[3]!==0x46) throw new Error('不是 ELF 文件');
if(b[4]!==0x02) throw new Error('不是 64 位 ELF');
if(b[5]!==0x01||b[18]!==0x3e) throw new Error('不是 x86_64 架构');
console.log('后端 ELF x86_64 校验通过');
" "${PKG}/app/server/fnwg-server"
node -e "
const fs=require('fs');
const b=fs.readFileSync(process.argv[1]);
if(b[0]!==0x7f||b[1]!==0x45||b[2]!==0x4c||b[3]!==0x46) throw new Error('Helper 不是 ELF 文件');
if(b[4]!==0x02||b[5]!==0x01||b[18]!==0x3e) throw new Error('Helper 不是 x86_64 架构');
console.log('Helper ELF x86_64 校验通过');
" "${PKG}/app/server/fnwg-helper"

echo "[8/10] 执行 fnpack build"
cd "${PKG}"
"${FNPACK}" build --nosign

echo "[9/10] 复制到目标产物名并生成 SHA256"
mkdir -p "${DIST}"
cp -f "${PKG}/com.ahlson.wireguard.client.fpk" "${DIST}/fn-wireguard-client-x86_64.fpk"
cd "${DIST}"
sha256sum fn-wireguard-client-x86_64.fpk > fn-wireguard-client-x86_64.fpk.sha256

echo "[10/10] 构建完成"
cat fn-wireguard-client-x86_64.fpk.sha256
ls -lh fn-wireguard-client-x86_64.fpk
