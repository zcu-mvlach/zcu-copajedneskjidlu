# Root Makefile - dispatches to platform-specific build scripts
# Usage:
#   make build
#   make run
#   make clean
#   make build-linux build-darwin build-windows
#   make release (builds linux/darwin/windows)

PROFILE 	   		?= release
VALID_PROFILES 		:= release debug
ifneq ($(filter $(PROFILE),$(VALID_PROFILES)),$(PROFILE))
$(error PROFILE must be one of: $(VALID_PROFILES))
endif

APP            		?= copajedneskjidlu
CMD_DIR        		?= .
MAIN_PKG       		?= $(CMD_DIR)
VERSION        		?=
LDFLAGS_release 	= -s -w -X main.version=$(VERSION) -X main.date=$(DATE)
LDFLAGS_debug   	= -X main.version=$(VERSION) -X main.date=$(DATE)
GCFLAGS_release 	=
GCFLAGS_debug   	= all=-N -l
BUILDFLAGS_release 	= -trimpath -buildvcs=false
BUILDFLAGS_debug   	= -trimpath
ifeq ($(OS),Windows_NT)
DATE ?= $(shell powershell -NoProfile -Command "[DateTime]::UtcNow.ToString('yyyy-MM-ddTHH:mm:ssZ')")
else
DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
endif

# choose platform makefile
ifeq ($(OS),Windows_NT)
PLAT_MK := build/Makefile.win
else
PLAT_MK := build/Makefile.unix
endif

.DEFAULT_GOAL := help

.PHONY: help build run fmt vet clean install tidy build-linux build-darwin build-windows release

help:
	@echo "Usage: make [target] [PROFILE=release|debug] [APP=gtx] [VERSION=x.y.z]"
	@echo "Targets:"
	@echo "  build        Build for current platform (default)"
	@echo "  run          Run the app"
	@echo "  fmt          gofmt on repo"
	@echo "  clean        Remove build outputs"
	@echo "  tidy         go mod tidy"
	@echo "  release      Build linux/darwin/windows artifacts into dist/"
	@echo "  build-linux  Build linux amd64"
	@echo "  build-darwin Build darwin amd64"
	@echo "  build-windows Build windows amd64"

# pass common variables through
MAKEVARS = APP=$(APP) MAIN_PKG=$(MAIN_PKG) \
           LDFLAGS="$(LDFLAGS_$(PROFILE))" GCFLAGS="$(GCFLAGS_$(PROFILE))" BUILDFLAGS="$(BUILDFLAGS_$(PROFILE))"

ifneq ($(strip $(BUILD_DIR)),)
MAKEVARS += BUILD_DIR=$(BUILD_DIR)
endif


build run fmt vet clean tidy build-linux build-darwin build-windows release:
	@$(MAKE) -f $(PLAT_MK) $(MAKEVARS) $@
