.PHONY: serve

APP_ORIGIN ?= http://localhost:3000
MOCK_PORT ?= 8080
COMPOSE = MOCK_PORT=$(MOCK_PORT) docker compose -f ../web/compose.yaml

# The mock login server and the application. Ctrl+C stops both. The values are test values that
# work only with the mock. Set APP_ORIGIN and MOCK_PORT when ports 3000 and 8080 are taken.
serve:
	@trap '$(COMPOSE) down' EXIT; trap 'exit 130' INT TERM; \
	$(COMPOSE) up -d --wait mock && \
	ZITADEL_ISSUER=http://localhost:$(MOCK_PORT)/zitadel \
	ZITADEL_CLIENT_ID=web-example \
	ZITADEL_CLIENT_SECRET=demo-secret \
	ZITADEL_REDIRECT_URL=$(APP_ORIGIN)/auth/callback \
	APP_ORIGIN=$(APP_ORIGIN) \
	ZITADEL_SECRET=0123456789abcdef0123456789abcdef \
	ZITADEL_SESSION_IDLE=3600 \
	ZITADEL_SESSION_MAX=86400 \
	cargo run
