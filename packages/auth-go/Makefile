.PHONY: docs

PKGSITE := golang.org/x/pkgsite/cmd/pkgsite@v0.8.0
PORT := 6061

# Writes the API pages to dist/api-docs, from a copy of Go's package site.
docs:
	mkdir -p dist/api-docs
	GOWORK=off GOBIN=$(CURDIR)/dist/bin go install $(PKGSITE)
	dist/bin/pkgsite -http=localhost:$(PORT) . ./ginauth ./mcpauth ./otelauth >dist/pkgsite.log 2>&1 & server=$$!; \
	trap 'kill $$server' EXIT; \
	for i in $$(seq 120); do curl -sfo /dev/null http://localhost:$(PORT)/go.zitadel.com/auth && break; sleep 1; done; \
	wget -q -r -l 6 -p -k -E -nH -P dist/api-docs -I /go.zitadel.com,/static,/third_party --reject-regex '[?](tab|GOOS)=' http://localhost:$(PORT)/go.zitadel.com/auth || true
	test -f dist/api-docs/go.zitadel.com/auth.html
