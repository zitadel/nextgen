.PHONY: docs spec lint build test

test:
	dotnet test --project tests/Zitadel.Auth.Tests
	$(MAKE) spec

# Runs the end-to-end specs against the mock login server. Needs Docker.
spec:
	dotnet test --project spec

# Writes the API pages to build/api, with docfx.
docs:
	dotnet tool exec docfx -- metadata src/Zitadel.Auth/Zitadel.Auth.csproj -o build/api

lint:
	dotnet format Zitadel.Auth.slnx --verify-no-changes

build:
	dotnet build Zitadel.Auth.slnx -warnaserror
	dotnet build Zitadel.Auth.slnx -c Release
