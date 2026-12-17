.DEFAULT_GOAL := help
.PHONY: help test build probe verify page serve manifest anchor key seal

# Everything runs in a container: the workstation needs a container engine,
# not Go. Podman by default; `make test ENGINE=docker` works the same.
ENGINE ?= podman
# Pinned by digest: what compiles the tool should be the bytes that were checked.
GO_IMAGE ?= golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1
GO = $(ENGINE) run --rm -v "$(CURDIR):/src" -w /src -e GOFLAGS=-buildvcs=false -e GOCACHE=/tmp/gocache -e HOME=/tmp $(GO_IMAGE)

# Sablier dates and signs the days: a checkout of it beside this one (the
# nightly workflow clones the pinned release there), run in PHP's image. The
# owner's key never leaves ~/.sablier: only `make seal`, on the owner's
# machine, mounts it.
SABLIER_DIR ?= ../sablier
SABLIER_KEY ?= $(HOME)/.sablier/registre.key
SABLIER_IMAGE ?= php:8.5-cli-alpine@sha256:d1fbbe78850d1eb9aa8f7da652ec5db61eb4c9377c8215cf5e23f3b528ed4f2b
SABLIER = $(ENGINE) run --rm -i -e HOME=/tmp -v "$(CURDIR):/app" -v "$(abspath $(SABLIER_DIR)):/sablier:ro" -w /app $(SABLIER_IMAGE) php /sablier/bin/sablier
SABLIER_SIGN = $(ENGINE) run --rm -i -e HOME=/tmp -v "$(CURDIR):/app" -v "$(abspath $(SABLIER_DIR)):/sablier:ro" \
	-v "$(dir $(SABLIER_KEY)):/keys:ro" -w /app $(SABLIER_IMAGE) php /sablier/bin/sablier
KEY_IN = /keys/$(notdir $(SABLIER_KEY))
TSA ?= http://time.certum.pl,http://timestamp.globalsign.com/tsa/r6advanced1,http://timestamp.digicert.com
ANCHOR ?= opentimestamps
# The tag of a Bitcoin attestation in an OpenTimestamps proof: present once
# the proof reaches a block, absent while the calendars still hold it.
BITCOIN = $$(printf '\005\210\226\015\163\327\031\001')

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-8s\033[0m %s\n", $$1, $$2}'

test: ## Check formatting, vet and run the tests
	@$(GO) sh -c 'test -z "$$(gofmt -l .)" || { gofmt -l .; echo "✗ not gofmt-ed"; exit 1; }; go vet ./... && go test ./...'

build: ## Build bin/registre for this machine's system
	@mkdir -p bin
	@$(GO) sh -c 'GOOS=$(shell uname -s | tr A-Z a-z) GOARCH=$(shell uname -m | sed s/x86_64/amd64/) CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/registre ./cmd/registre'
	@printf '  bin/registre\n'

# probe exits 1 when a site is down, after writing it down: that is a round
# recorded, not a failure. make would turn it into its own exit status 2 and
# the workflow would stop before committing the outage, so it is said here.
probe: ## Measure every target once and append to the journal (as the workflow does)
	@$(GO) go run ./cmd/registre probe --from=$(or $(FROM),local); s=$$?; \
	 if [ $$s -eq 1 ]; then echo "  a site is down: written in the journal"; exit 0; fi; exit $$s

verify: ## Check the whole journal's chain
	@$(GO) go run ./cmd/registre verify journal

page: ## Draw site/index.html from the journal
	@$(GO) go run ./cmd/registre site

manifest: ## Write the manifest of every closed day (the nightly workflow does)
	@$(GO) go run ./cmd/registre manifest

anchor: ## Anchor the new manifests in Bitcoin, complete the pending proofs (nightly)
	@for m in sceaux/*/manifest.json; do \
		[ -f "$$m" ] && [ ! -f "$$m.ots" ] || continue; \
		$(SABLIER) anchor "$$m" --lang=fr || exit 1; \
	 done
	@for p in sceaux/*/*.ots; do \
		[ -f "$$p" ] || continue; LC_ALL=C grep -aq "$(BITCOIN)" "$$p" && continue; \
		echo "  $$p"; $(SABLIER) anchor "$$p" --lang=fr || exit 1; \
	 done

key: ## Make the owner's signing key in ~/.sablier, once
	@$(ENGINE) run --rm -i -e HOME=/tmp -v "$(abspath $(SABLIER_DIR)):/sablier:ro" -v "$(dir $(SABLIER_KEY)):/keys" \
		$(SABLIER_IMAGE) php /sablier/bin/sablier keygen --out=$(KEY_IN) --lang=fr

seal: ## Sign with the owner's key every day whose anchoring is complete (on the owner's machine)
	@test -f "$(SABLIER_KEY)" || { echo "✗ no key at $(SABLIER_KEY): make key"; exit 1; }
	@for d in sceaux/*/; do \
		d=$${d%/}; [ -f "$$d/seal.sig" ] && continue; \
		if ! LC_ALL=C grep -aqs "$(BITCOIN)" "$$d/manifest.json.ots"; then echo "  $$d: anchoring not complete yet"; continue; fi; \
		$(SABLIER_SIGN) seal "$$d" --sign=$(KEY_IN) --timestamp=$(TSA) --anchor=$(ANCHOR) --lang=fr || exit 1; \
	 done

serve: ## Serve the page from site/ on http://127.0.0.1:8099
	@cd site && python3 -m http.server 8099 --bind 127.0.0.1
