.PHONY: serve

serve:
	@composer install --quiet --no-interaction
	@set -a; . ./.env; set +a; php -S localhost:3002 -t public public/index.php
