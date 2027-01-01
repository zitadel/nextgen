.PHONY: docs lint build test spec

MODULES := . gin echo fiber examples spec gin/spec

PKGSITE := golang.org/x/pkgsite/cmd/pkgsite@v0.8.0
PORT := 6061
DOCS := dist/api-docs

# Writes the API pages to dist/api-docs, from a copy of Go's package site, without
# the internal packages and the examples.
docs:
	mkdir -p $(DOCS)
	GOWORK=off GOBIN=$(CURDIR)/dist/bin go install $(PKGSITE)
	dist/bin/pkgsite -http=localhost:$(PORT) . ./gin ./echo ./fiber >dist/pkgsite.log 2>&1 & server=$$!; \
	trap 'kill $$server' EXIT; \
	for i in $$(seq 120); do curl -sfo /dev/null http://localhost:$(PORT)/go.zitadel.com/auth && break; sleep 1; done; \
	wget -q -r -l 6 -p -k -E -nH -P $(DOCS) -I /go.zitadel.com,/static,/third_party --reject-regex '[?](tab|GOOS)=|/(internal|examples)([/.@?]|$$)' http://localhost:$(PORT)/go.zitadel.com/auth || true
	test -f $(DOCS)/go.zitadel.com/auth.html

lint:
	test -z "$$(gofmt -l . | tee /dev/stderr)"
	config="$$PWD/.golangci.yml"; for module in $(MODULES); do \
		(cd $$module && go vet ./... && go fix -diff -omitzero=false ./... && golangci-lint run --config "$$config") || exit 1; \
	done

build:
	for module in $(MODULES); do (cd $$module && go build ./...) || exit 1; done

test:
	for module in $(MODULES); do (cd $$module && go test -count=1 -timeout 5m ./...) || exit 1; done

spec:
	for module in spec gin/spec; do (cd $$module && go test -count=1 -timeout 10m ./...) || exit 1; done
