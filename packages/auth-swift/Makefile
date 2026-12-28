.PHONY: test adapters check docs spec lint build

# Set in the dev container: linking in a mounted folder can fail on macOS.
scratch = $(if $(SWIFT_SCRATCH_ROOT),--scratch-path $(SWIFT_SCRATCH_ROOT)/$(1))

# Fails a hung test run in the dev container while its log can still be read.
limit = $(if $(SWIFT_SCRATCH_ROOT),timeout --kill-after=10 300)

test:
	$(limit) swift test --no-parallel $(call scratch,library)
	$(MAKE) spec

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
	$(limit) swift test --package-path spec $(call scratch,spec)

lint:
	swift format lint --recursive --strict Package.swift Sources Tests \
		vapor-adapter/Package.swift vapor-adapter/Sources \
		hummingbird-adapter/Package.swift hummingbird-adapter/Sources \
		mcp-adapter/Package.swift mcp-adapter/Sources \
		examples/Package.swift examples/web/Sources examples/api/Sources examples/hosted/Sources \
		examples/mcp/Package.swift examples/mcp/Sources \
		spec/Package.swift spec/Tests

build:
	swift build --build-tests $(call scratch,library)
	for package in vapor-adapter hummingbird-adapter mcp-adapter examples/mcp examples; do \
		swift build --package-path "$$package" $(call scratch,$$package) || exit 1; \
	done
