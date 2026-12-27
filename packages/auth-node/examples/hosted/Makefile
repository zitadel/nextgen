.PHONY: serve

# Starts the application on http://localhost:3000 with the values of .env.
serve:
	@cd ../../../.. && pnpm install --silent && pnpm turbo run build --filter=@zitadel/auth >/dev/null
	@node --env-file=.env src/main.ts
