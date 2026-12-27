.PHONY: serve

COMPOSE := docker compose -p zitadel-example-gin -f ../../../../auth-testdata/demo/compose.yaml

# Starts the mock login server and the app, and stops both at the end. The
# values are test values for the mock only.
serve:
	@trap '$(COMPOSE) down' EXIT; trap 'exit 130' INT TERM; \
	$(COMPOSE) up -d --wait mock && \
	ZITADEL_ISSUER=http://localhost:8080/zitadel \
	ZITADEL_CLIENT_ID=web-example \
	ZITADEL_CLIENT_SECRET=demo-secret \
	ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback \
	ZITADEL_SECRET=0123456789abcdef0123456789abcdef \
	ZITADEL_SESSION_IDLE=3600 \
	ZITADEL_SESSION_MAX=86400 \
	GOWORK=off go run .
