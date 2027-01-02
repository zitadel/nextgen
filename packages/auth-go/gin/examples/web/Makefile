.PHONY: serve

APP_ORIGIN ?= http://localhost:3000
MOCK_PORT ?= 8080
COMPOSE := docker compose -f compose.yaml

# Starts the mock login server and the application, and stops both at the end.
# The values are test values for the mock only. Set APP_ORIGIN and MOCK_PORT when
# ports 3000 and 8080 are taken.
serve:
	@trap '$(COMPOSE) down' EXIT; trap 'exit 130' INT TERM; \
	MOCK_PORT=$(MOCK_PORT) $(COMPOSE) up -d --wait mock && \
	ZITADEL_ISSUER=http://localhost:$(MOCK_PORT)/zitadel \
	ZITADEL_CLIENT_ID=web-example \
	ZITADEL_CLIENT_SECRET=demo-secret \
	APP_ORIGIN=$(APP_ORIGIN) \
	ZITADEL_REDIRECT_URL=$(APP_ORIGIN)/auth/callback \
	ZITADEL_SECRET=0123456789abcdef0123456789abcdef \
	ZITADEL_SESSION_IDLE=3600 \
	ZITADEL_SESSION_MAX=86400 \
	GOWORK=off go run .
