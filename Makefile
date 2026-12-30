SHELL := /bin/bash
ARCH ?= $(shell go env GOARCH)
VERSION ?= v1.0.0
.PHONY: build all package install verify

build:
	bash scripts/build.sh $(ARCH)

all:
	bash scripts/build.sh amd64 arm64 armv7 riscv64

package: all
	bash scripts/package.sh "$(VERSION)"

verify:
	go mod verify
	go vet ./...

install:
	bash scripts/install.sh install
