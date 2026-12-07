.PHONY: dev frontend build test sign

RELEASE_DIR ?= out
WEB_DIST = $(abspath frontend/dist)

dev:
	go run .

frontend:
	npm --prefix frontend ci
	npm --prefix frontend run build -- --outDir "$(WEB_DIST)"

build: WEB_DIST = $(abspath $(RELEASE_DIR)/frontend/dist)
build: frontend
	go build -o "$(RELEASE_DIR)/" .

test:
	go test ./...

sign:
	go build -o out/ ./cmd/sign
