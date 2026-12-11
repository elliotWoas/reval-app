.PHONY: run run-all run-telegram build test test-race test-short integration lint vet fmt web-install web-build web-dev web-test web-typecheck dev-api build-all package

run:
	go run ./cmd/bot

run-all: web-build
	go run ./cmd/bot -mini-app

run-telegram: build-all
	scripts/dev-tunnel.sh --run

build:
	go build -o bin/taskbot ./cmd/bot

test:
	go test ./...

test-short:
	go test -short ./...

# -race needs cgo (a C compiler); on Windows install gcc (e.g. via MSYS2) first.
test-race:
	CGO_ENABLED=1 go test -race ./...

integration:
	go test -count=1 ./test/integration/...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal test

lint:
	golangci-lint run ./...

# ---- Mini App frontend (web/). Node 20+ and npm are needed only to build it.

web-install:
	cd web && npm ci

web/node_modules/.package-lock.json: web/package.json web/package-lock.json
	$(MAKE) web-install

web-build: web/node_modules/.package-lock.json
	cd web && npm run build

web-typecheck:
	cd web && npm run typecheck

web-test:
	cd web && npm test

# Vite dev server on :5173, proxying /api to the Go API on :8081
web-dev:
	cd web && npm run dev

# In-memory API with sample data for frontend work (no Telegram, no MongoDB). AS=member to act as a member.
dev-api:
	go run ./cmd/devserver -as $(or $(AS),owner)

# Bot + Mini App: build the frontend, then the Go binary that serves it
build-all: web-build build

# Server package: static Linux binary + frontend + config + install script -> dist/taskbot-linux-amd64.tar.gz
package: web-build
	rm -rf dist/taskbot && mkdir -p dist/taskbot/web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/taskbot/taskbot ./cmd/bot
	cp -r configs locales dist/taskbot/
	cp -r web/dist dist/taskbot/web/dist
	cp deployments/install.sh deployments/taskbot.service dist/taskbot/
	tar -C dist -czf dist/taskbot-linux-amd64.tar.gz taskbot
	@echo "dist/taskbot-linux-amd64.tar.gz"
