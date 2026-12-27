.PHONY: serve

# The mock login server of the to-do demo, in a project of its own.
MOCK = docker compose -p zitadel-example-laravel -f ../../../../auth-testdata/demo/compose.yaml

# The application on http://localhost:3000 against the mock. These values work only with the mock.
serve:
	@composer install --quiet --no-interaction
	@trap '$(MOCK) down' EXIT; trap 'exit 130' INT TERM; \
	$(MOCK) up -d --wait mock && \
	APP_KEY="base64:$$(openssl rand -base64 32)" \
	ZITADEL_ISSUER=http://localhost:8080/zitadel \
	ZITADEL_CLIENT_ID=laravel-example \
	ZITADEL_CLIENT_SECRET=demo-secret \
	ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback \
	ZITADEL_SECRET="$$(openssl rand -hex 32)" \
	ZITADEL_SESSION_IDLE=3600 \
	ZITADEL_SESSION_MAX=28800 \
	php -S localhost:3000 -t public public/index.php
