.PHONY: serve

# Starts the to-do server on http://localhost:3002/mcp with the values of .env.
serve:
	@composer install --quiet --no-interaction
	@set -a; . ./.env; set +a; php -S localhost:3002 -t public public/index.php
