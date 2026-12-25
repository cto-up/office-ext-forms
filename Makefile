.PHONY: test test-browser deploy

test:
	npm test && go vet ./... && go test ./...

test-browser: ## Chromium and WebKit, on the real service with a fake Office
	npm run test:browser

deploy: ## 404Ville's own servers. For yours, see "On a server" in README.md
	@script=$$(glab api --hostname gitlab.com "projects/ctoup%2Foffice-extensions/repository/files/deploy%2Fship.sh/raw?ref=main") && bash -c "$$script"
