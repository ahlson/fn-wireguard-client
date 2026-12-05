GO := ./tools/go/bin/go
FNPACK := ./fnpack.exe
PKG := ./fn-wireguard-client
DIST := ./dist

.PHONY: all deps test frontend backend fpk clean verify

all: test fpk

deps:
	cd frontend && npm ci --no-audit --no-fund

test:
	cd backend && ../$(GO) test ./...

frontend: deps
	cd frontend && npm run build
	rm -rf $(PKG)/app/ui/assets $(PKG)/app/ui/index.html
	cp -a frontend/dist/. $(PKG)/app/ui/

backend:
	cd backend && GOOS=linux GOARCH=amd64 CGO_ENABLED=0 ../$(GO) build -trimpath -ldflags="-s -w" -o ../$(PKG)/app/server/fnwg-server .
	chmod 0755 $(PKG)/app/server/fnwg-server
	chmod 0755 $(PKG)/cmd/*

verify:
	node -e "const fs=require('fs');for(const p of ['config/privilege','config/resource','app/ui/config']){JSON.parse(fs.readFileSync('$(PKG)/'+p,'utf8'));}console.log('JSON ok')"

fpk:
	bash ./build.sh

clean:
	rm -rf frontend/dist $(DIST)/* $(PKG)/fn-wireguard-client.fpk
