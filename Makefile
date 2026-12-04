MODULES := $(wildcard */go.mod)
MODULE_DIRS := $(patsubst %/go.mod,%,$(MODULES))

.PHONY: all test vet fmt fmt-check fix fix-check check-work tidy build clean

all: check-work fmt vet test

test:
	@for dir in $(MODULE_DIRS); do \
		echo "==> go test $$dir"; \
		(cd "$$dir" && go test -race -v ./...) || exit 1; \
	done

vet:
	@for dir in $(MODULE_DIRS); do \
		echo "==> go vet $$dir"; \
		(cd "$$dir" && go vet ./...) || exit 1; \
	done

fmt:
	$(if $(MODULE_DIRS),gofmt -s -w $(MODULE_DIRS))

fmt-check:
	@unformatted=$$(if [ -n "$(MODULE_DIRS)" ]; then gofmt -s -l $(MODULE_DIRS); fi); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

fix:
	@for dir in $(MODULE_DIRS); do \
		echo "==> go fix $$dir"; \
		(cd "$$dir" && go fix ./...) || exit 1; \
	done

fix-check:
	@for dir in $(MODULE_DIRS); do \
		echo "==> go fix -diff $$dir"; \
		(cd "$$dir" && go fix -diff ./...) || exit 1; \
	done

check-work:
	@actual=$$(go list -m -f '{{.Dir}}' | sort); \
	expected=$$(for dir in $(MODULE_DIRS); do echo "$(CURDIR)/$$dir"; done | sort); \
	if [ "$$actual" != "$$expected" ]; then \
		echo "go.work is out of sync with */go.mod:"; \
		echo "in go.work:"; \
		echo "$$actual"; \
		echo "on disk:"; \
		echo "$$expected"; \
		exit 1; \
	fi

tidy:
	@for dir in $(MODULE_DIRS); do \
		echo "==> go mod tidy $$dir"; \
		(cd "$$dir" && GOWORK=off go mod tidy) || exit 1; \
	done
	go work sync

build:
	@mkdir -p bin
	@for dir in $(MODULE_DIRS); do \
		echo "==> go build $$dir"; \
		(cd "$$dir" && go build -buildvcs=false -o "$(CURDIR)/bin/" ./cmd/...) || exit 1; \
	done

clean:
	rm -rf bin
