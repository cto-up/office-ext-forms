.PHONY: test test-browser deploy

test:
	npm test && go vet ./... && go test ./...

test-browser: ## Chromium and WebKit, on the real service with a fake Office
	npm run test:browser

DEPLOY_FROM ?= $(shell git config office.deploy-from)

deploy: ## 404Ville's own servers. For yours, see "On a server" in README.md
	@[ -n "$(DEPLOY_FROM)" ] || { echo "Say which GitLab project deploys: git config office.deploy-from <group>/<project>"; exit 1; }
	@script=$$(glab api --hostname gitlab.com "projects/$(subst /,%2F,$(DEPLOY_FROM))/repository/files/deploy%2Fship.sh/raw?ref=main") && bash -c "$$script"
