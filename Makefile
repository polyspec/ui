# The shared checks of polyspec come from the release of its tools, in var/node_modules.
KIT_VERSION := v0.0.124
export PATH := $(PATH):$(HOME)/.cargo/bin
KIT := var/node_modules/@polyspec/kit/dist

.PHONY: builds web test-behavior behavior test-random pieces test-contract test-ts test-gallery install hooks check docs-check wording-check test test-go test-rust
install: ## Download the shared checks and install the hooks
	mkdir -p var
	gh release download $(KIT_VERSION) -R polyspec/kit -p 'polyspec-kit-*.tgz' -D var --clobber
	npm install --prefix var --ignore-scripts --no-audit --no-fund --no-save ./var/polyspec-kit-$(KIT_VERSION:v%=%).tgz
	$(MAKE) hooks
hooks: ## Run the checks at every commit
	node $(KIT)/git-hooks.mjs install --hooks-path .githooks --hook pre-commit --hook commit-msg
check: docs-check wording-check test-contract builds ## All checks that run at every commit
builds: ## Every package builds, with its tests
	cd packages/go && CGO_ENABLED=0 go vet ./...
	cd packages/rust && cargo check --release --tests
docs-check: ## Links, checklists and twins of the documents
	node $(KIT)/check-documents.mjs --checklist-place --private-path /Users/
wording-check: ## No person, conversation, tool or private path in documents, sources and messages
	node scripts/check-wording.mjs
test-contract: ## The tokens and the components keep their own rules
	node --test "tests/contract/*.test.mjs"
	node scripts/catalog.mjs --check
test-ts: ## The web package: components to pieces
	cd packages/ts && npm ci --ignore-scripts --no-audit --no-fund && npx tsc && node --test "tests/*.test.mjs"
	node tests/pieces/make.mjs --check
	node tests/pieces/boxes.mjs --check
	node tests/screen/make.mjs --check
pieces: ## Write the cases of the pieces again after a change of the components
	node tests/pieces/make.mjs
	node tests/pieces/boxes.mjs
	node scripts/catalog.mjs
	node tests/screen/make.mjs
test-gallery: test-ts ## Every component in Chrome, with every height on the grid and every middle in the middle
	node examples/gallery/check.mjs
test: test-contract test-gallery test-behavior test-random
behavior: ## Write the steps of the behavior again after a change of the components or of the web package
	COUNT=160 node tests/behavior/make.mjs
test-behavior: test-ts test-go test-rust ## A mouse, a wheel and a keyboard do the same in Chrome, Go and Rust
	COUNT=160 node tests/behavior/make.mjs --check
test-random: ## Random screens are the same in Chrome, Go and Rust
	tests/random/run.sh
web: ## The web package as one file, packages/ts/dist/web.js
	cd packages/ts && npm ci --ignore-scripts --no-audit --no-fund && npm run -s web
test-go:
	cd packages/go && CGO_ENABLED=0 go test -count=1 ./...
test-rust:
	cd packages/rust && cargo test --release
