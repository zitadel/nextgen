.PHONY: test adapters check

test:
	swift test

adapters:
	cd vapor-adapter && swift build
	cd hummingbird-adapter && swift build
	cd mcp-adapter && swift build

check:
	$(MAKE) -C examples/mcp check
