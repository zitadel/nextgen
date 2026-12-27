.PHONY: serve

# Starts the application on http://localhost:3000 with the values of .env.
serve:
	@composer install --quiet --no-interaction
	@set -a; . ./.env; set +a; php -S localhost:3000 -t public public/index.php
