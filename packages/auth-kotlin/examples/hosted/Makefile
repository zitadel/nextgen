.PHONY: serve

# Starts the application on http://localhost:3000 with the values of .env.
serve:
	@set -a; . ./.env; set +a; cd ../.. && ./gradlew --no-daemon -q :example-hosted:run
