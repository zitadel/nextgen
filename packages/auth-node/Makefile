.PHONY: docs spec lint build test

# Writes the API pages to dist/api-docs.
docs:
	pnpm run docs:api

# End-to-end specs against the mock OAuth server, which needs Docker.
spec:
	pnpm run build
	pnpm run test:e2e

lint:
	pnpm run lint
	pnpm run typecheck

build:
	pnpm run build

test:
	pnpm run test
	$(MAKE) spec
