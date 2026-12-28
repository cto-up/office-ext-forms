SHELL := /bin/bash
.DEFAULT_GOAL := help
.PHONY: help install dev test test-browser check test-all build pack submit

# The address of your Office. Once for all: git config office.address https://acme.office.example
OFFICE ?= $(shell git config office.address)
ifneq ($(strip $(OFFICE)),)
export OFFICE_URL := $(if $(findstring ://,$(OFFICE)),,https://)$(strip $(OFFICE))
endif

help: ## What you can run
	@awk -F':.*## ' '/^[a-z-]+:.*## / { printf "  make %-14s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

install: ## The packages, and the browsers of the tests
	npm install
	npx playwright install chromium webkit
	go mod download

dev: ## Forms in your test organization, again at each save. Ctrl+C removes it
	npm run dev

test: ## The pages, then the service. OFFICE_EXT_TEST_DSN: a database to throw away
	npm test
	go vet ./... && go test -count=1 ./...

test-browser: ## Chromium and WebKit, on the real service with a fake Office. It needs OFFICE_EXT_TEST_DSN
	npm run test:browser

check: ## What Office's catalog would refuse
	npm run check

test-all: test test-browser ## Everything, before a push

build: ## The page as Office takes it
	npm run build

pack: ## extension.zip, to add it to one organization by hand
	npm run pack

submit: ## This version to the catalog: OFFICE=https://acme.office.example. It asks for the provider's key
	@[ -n "$$OFFICE_URL" ] || { echo "Say which Office: make submit OFFICE=https://acme.office.example"; exit 1; }
	@if [ -z "$$OFFICE_PROVIDER_KEY" ]; then \
	  read -rsp "Provider's key (nothing is displayed): " OFFICE_PROVIDER_KEY; echo; export OFFICE_PROVIDER_KEY; \
	fi; \
	npm run submit

.PHONY: deploy
DEPLOY_FROM ?= $(shell git config office.deploy-from)

deploy: ## 404Ville's own servers. For yours, see "On a server" in README.md
	@[ -n "$(DEPLOY_FROM)" ] || { echo "Say which GitLab project deploys: git config office.deploy-from <group>/<project>"; exit 1; }
	@script=$$(glab api --hostname gitlab.com "projects/$(subst /,%2F,$(DEPLOY_FROM))/repository/files/deploy%2Fship.sh/raw?ref=main") && bash -c "$$script"
