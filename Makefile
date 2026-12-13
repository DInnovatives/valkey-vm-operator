.PHONY: check fmt vet test shellcheck build

# What CI runs on every push.
check: fmt vet test shellcheck

fmt:
	@bad=$$(gofmt -l cmd internal); if [ -n "$$bad" ]; then echo "not formatted:"; echo "$$bad"; exit 1; fi

vet:
	go vet ./...

test:
	go test ./...

shellcheck:
	@files=$$(git ls-files -co --exclude-standard '*.sh'); \
	if [ -n "$$files" ]; then shellcheck $$files; else echo "shellcheck: no scripts yet"; fi

# One static program per CPU kind. -trimpath keeps local folder names out of it.
build:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o bin/valkey-vm-linux-arm64 ./cmd/valkey-vm
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o bin/valkey-vm-linux-amd64 ./cmd/valkey-vm
