BINARY := bin/smolagent
GOBIN := $(shell go env GOPATH)/bin

.PHONY: build test vet check clean setup-crush setup-crush-linux setup-opencode setup-pi checks staticcheck osv-scanner gosec install-tools

build:
	go build -o $(BINARY) ./cmd/smolagent

test:
	go test -race ./...

vet:
	go vet ./...

check: vet test
	for script in setup.sh run.sh serial-resize.sh; do sh -n "$$script" || exit 1; done

setup-crush: build
	./$(BINARY) setup crush

setup-crush-linux: build
	./$(BINARY) setup crush-linux

setup-opencode: build
	./$(BINARY) setup opencode

setup-pi: build
	./$(BINARY) setup pi

checks: staticcheck osv-scanner gosec

staticcheck: install-tools
	$(GOBIN)/staticcheck ./...

osv-scanner: install-tools
	$(GOBIN)/osv-scanner scan source -r .

gosec: install-tools
	$(GOBIN)/gosec ./...

install-tools:
	@command -v $(GOBIN)/staticcheck >/dev/null 2>&1 || \
		(echo "installing staticcheck..." && go install honnef.co/go/tools/cmd/staticcheck@latest)
	@$(GOBIN)/osv-scanner --version 2>/dev/null | grep -q 'version: 2\.' || \
		(echo "installing osv-scanner v2..." && go install github.com/google/osv-scanner/v2/cmd/osv-scanner@latest)
	@command -v $(GOBIN)/gosec >/dev/null 2>&1 || \
		(echo "installing gosec..." && go install github.com/securego/gosec/v2/cmd/gosec@latest)

clean:
	rm -rf bin
