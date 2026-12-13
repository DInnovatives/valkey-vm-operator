.PHONY: check fmt vet lint forbidden test shellcheck build

# What CI runs on every push.
check: fmt vet lint forbidden test shellcheck

fmt:
	@bad=$$(gofmt -l cmd internal); if [ -n "$$bad" ]; then echo "not formatted:"; echo "$$bad"; exit 1; fi

vet:
	go vet ./...

# The rules are in .golangci.yml. The tool runs on Linux, so the files of a
# Linux build are checked.
lint:
	GOOS=linux CGO_ENABLED=0 golangci-lint run

# Two things the linter can't see. Testify and Kubernetes stay out of go.mod. And
# what only a test may switch on (the halt hook, KitDebug, restart mode "always",
# a clock that can be set) stays in files with the build tag kit.
forbidden:
	@if grep -nE 'testify|k8s\.io/' go.mod; then echo "go.mod: not allowed here"; exit 1; fi
	@bad=0; for f in $$(grep -rlE 'VALKEY_VM_HALT_AT|KitDebug|"always"|^func \([a-zA-Z_]+ [^)]*\) Now\(' cmd internal --include='*.go' --exclude='*_test.go'); do \
		grep -q '^//go:build kit$$' $$f || { echo "$$f: a test switch needs //go:build kit"; bad=1; }; \
	done; exit $$bad

test:
	go test ./...

shellcheck:
	@files=$$(git ls-files -co --exclude-standard '*.sh'); \
	if [ -n "$$files" ]; then shellcheck $$files; else echo "shellcheck: no scripts yet"; fi

# One static program per CPU kind. -trimpath keeps local folder names out of it.
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o bin/valkey-vm-linux-arm64 ./cmd/valkey-vm
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o bin/valkey-vm-linux-amd64 ./cmd/valkey-vm
