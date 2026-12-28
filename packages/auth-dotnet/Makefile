.PHONY: docs test

test:
	dotnet test --project tests/Zitadel.Auth.Tests

# Writes the API pages to build/api, with docfx.
docs:
	dotnet tool exec docfx -- metadata src/Zitadel.Auth/Zitadel.Auth.csproj -o build/api
