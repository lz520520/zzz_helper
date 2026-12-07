.PHONY: dev frontend prepare build test sign
.DEFAULT_GOAL := dev

RELEASE_DIR ?= out
export CGO_ENABLED := 0
OCR_TARGET := $(shell go env GOOS)-$(shell go env GOARCH)
OCR_BUNDLE := internal/ocr/assets/$(OCR_TARGET).zip

$(OCR_BUNDLE): cmd/prepare-ocr/main.go
	go run ./cmd/prepare-ocr

frontend:
	npm --prefix frontend ci
	npm --prefix frontend run build

prepare: frontend $(OCR_BUNDLE)

dev: prepare
	go run .

build: prepare
	go build -trimpath -ldflags="-s -w" -o "$(RELEASE_DIR)/" .

test: prepare
	go test -count=1 ./...

sign:
	go build -o out/ ./cmd/sign
