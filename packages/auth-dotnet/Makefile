.PHONY: docs spec test

test:
	dotnet test --project tests/Zitadel.Auth.Tests

# Runs the end-to-end specs against the mock login server. Needs Docker.
spec:
	dotnet test --project spec

# Writes the API pages to build/api, with docfx.
docs:
	dotnet tool exec docfx -- metadata src/Zitadel.Auth/Zitadel.Auth.csproj -o build/api
