SHELL := /bin/bash

GO ?= go
IMAGE_REGISTRY ?= mall
IMAGE_TAG ?= dev

.DEFAULT_GOAL := help

ifndef CI
# Local builds must not depend on an agent remembering to source a script.
# Keep these paths in sync with scripts/dev-env.sh and AGENTS.md §7.
TMP_DIR := $(CURDIR)/.tmp
$(shell mkdir -p "$(TMP_DIR)/gotmp" "$(TMP_DIR)/gopath" "$(TMP_DIR)/gocache" "$(TMP_DIR)/modcache" "$(TMP_DIR)/golangci-cache")
override GOCACHE := $(TMP_DIR)/gocache
override GOMODCACHE := $(TMP_DIR)/modcache
override GOPATH := $(TMP_DIR)/gopath
override GOTMPDIR := $(TMP_DIR)/gotmp
override GOLANGCI_LINT_CACHE := $(TMP_DIR)/golangci-cache
override PATH := $(TMP_DIR)/bin:$(PATH)
override GOFLAGS := -mod=readonly
override GOSUMDB := off
export GOCACHE GOMODCACHE GOPATH GOTMPDIR GOLANGCI_LINT_CACHE PATH GOFLAGS GOSUMDB
endif

.PHONY: help build test fmt fmt-check vet verify ai-eval ai-pref-eval ai-rag-eval api-check check-ai-mesh image runtime-conformance pre-main-guard fixture-check redis-scope-test eval-guardrails

help:
	@echo "mall-ai - AI Runtime v2 service and ai-domain contracts"
	@echo ""
	@echo "Usage: make [target]"
	@echo ""
	@echo "  build            build ai and eval commands"
	@echo "  test             go test ./..."
	@echo "  vet              go vet ./..."
	@echo "  fmt / fmt-check  gofmt cmd internal"
	@echo "  verify           fmt-check vet test api-check"
	@echo "  ai-eval          live AI quality/latency cases (needs deployed stack)"
	@echo "  ai-pref-eval     live preference A/B benchmark (needs deployed stack)"
	@echo "  ai-rag-eval      live RAG hit@k harness (needs deployed stack)"
	@echo "  api-check        contracts/ai standalone module build/vet"
	@echo "  runtime-conformance  no-network runtime boundary + YAML conformance + v2/CDC/fixture tests"
	@echo "  redis-scope-test     SPEC-0043 session scope/LRU/sidecar/cutover tests against TEST_REDIS_ADDR"
	@echo "  pre-main-guard       block draft contracts/ai references from reaching main (T019)"
	@echo "  fixture-check        assert eval fixture redaction rules (Q2/§5-2)"
	@echo "  check-ai-mesh    UAT-only: AI SA read/write mesh probes (needs kubectl)"
	@echo "  image            docker build mall/ai:$(IMAGE_TAG)"

build:
	@set -e; for c in ai ai-eval ai-pref-eval ai-rag-eval; do \
		echo ">> go build ./cmd/$$c"; $(GO) build ./cmd/$$c; \
	done

test:
	$(GO) test ./...

fmt:
	@gofmt -l -w $$(find cmd internal -name '*.go')

fmt-check:
	@out=$$(gofmt -l cmd internal); \
	if [ -n "$$out" ]; then \
		echo "gofmt required for:"; echo "$$out"; exit 1; \
	fi

vet:
	$(GO) vet ./...

verify: fmt-check vet test api-check pre-main-guard fixture-check eval-guardrails
	@echo "verify: OK"

ai-pref-eval:
	$(GO) run ./cmd/ai-pref-eval

ai-rag-eval:
	$(GO) run ./cmd/ai-rag-eval -cases deploy/eval/rag-cases.yaml

ai-eval:
	$(GO) run ./cmd/ai-eval -cases deploy/eval/ai-cases.yaml

api-check:
	@cd contracts/ai && $(GO) mod verify && $(GO) build ./... && $(GO) vet ./...
runtime-conformance:
	$(GO) test ./internal/ai/runtime/... ./internal/services/ai/ -run 'TestRuntimeBoundary|TestConformance|TestProductionMockEngineBoundaries|TestMock(Shape|Determinism|CartDraft)|TestC4|TestV2|TestCbScenarios|TestFixture' -count=1

# Real-Redis regression for SPEC-0043 state semantics. Needs TEST_REDIS_ADDR
# (plain Redis is enough; the targeted tests do not use Redis Search/JSON).
redis-scope-test:
	@test -n "$$TEST_REDIS_ADDR" || (echo "set TEST_REDIS_ADDR, e.g. 127.0.0.1:6379" >&2; exit 2)
	TEST_REDIS_ADDR="$$TEST_REDIS_ADDR" $(GO) test ./internal/services/ai -count=1 -run '^(TestSessionScope|TestScope|TestPref|TestFeedback|TestUsageDayAttribution|TestSidecarWrittenOnChat|TestCutoverOldKeyVoid|TestOldKeysNeverRead_StaticGuard|TestLoadGhostCannotPoisonResidency|TestPreferencesAreUserScoped|TestChatEmitsOwnerScopedPreferenceAttribution|TestRedisUsageStore)'

# SPEC-0044 T016/MN-11: the Q6 guardrail thresholds are a CI gate, not a manual
# note — the corpus eval runs in-process (no network, no credentials).
eval-guardrails:
	$(GO) run ./cmd/ai-guardrails-eval

pre-main-guard:
	./scripts/pre-main-guard.sh

fixture-check:
	./scripts/assert-fixture-redaction.sh

check-ai-mesh:
	./scripts/check-ai-mesh.sh

image:
	docker build -t $(IMAGE_REGISTRY)/ai:$(IMAGE_TAG) .
