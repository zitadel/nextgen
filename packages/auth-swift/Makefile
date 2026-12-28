.PHONY: test adapters check docs spec

test:
	swift test

adapters:
	cd vapor-adapter && swift build
	cd hummingbird-adapter && swift build
	cd mcp-adapter && swift build

check:
	$(MAKE) -C examples/mcp check

# Writes the API pages to .build/api-docs.
docs:
	# The graph of the test target fails to extract; the two libraries are written first.
	-swift package dump-symbol-graph
	mkdir -p .build/symbols
	cp "$$(swift build --show-bin-path)"/../symbolgraph/Zitadel*.json .build/symbols/
	$$(command -v docc || echo xcrun docc) convert --fallback-display-name ZitadelAuth \
		--fallback-bundle-identifier com.zitadel.auth \
		--additional-symbol-graph-dir .build/symbols --output-dir .build/api-docs

# End-to-end specs against the mock OAuth server, which needs Docker.
spec:
	swift test --package-path spec
