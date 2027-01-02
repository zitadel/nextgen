.PHONY: docs spec lint build test

# Writes the API pages to dist/api-docs.
docs:
	uv run --all-extras --with pdoc pdoc -o dist/api-docs zitadel_auth

# End-to-end specs against the mock OAuth server, which needs Docker.
spec:
	uv run --all-extras pytest spec

lint:
	uv run --all-extras ruff format --check src tests spec examples
	uv run --all-extras ruff check src tests spec examples
	uv run --all-extras mypy

build:
	uv sync --all-extras

test:
	uv run --all-extras pytest
	$(MAKE) spec
