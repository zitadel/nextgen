.PHONY: docs spec

# Writes the API pages to dist/api-docs.
docs:
	uv run --all-extras --with pdoc pdoc -o dist/api-docs zitadel_auth

# End-to-end specs against the mock OAuth server, which needs Docker.
spec:
	uv run --all-extras pytest spec
