.PHONY: serve

# The mock login server of the demo, under a name of its own.
COMPOSE = docker compose -p zitadel-example-java -f ../../../auth-testdata/demo/compose.yaml

# Starts the mock login server and the application on http://localhost:3000. Ctrl+C stops both.
# The values are test values that work only with the mock.
serve:
	@cd ../.. && mvn -B -q package -DskipTests
	@trap '$(COMPOSE) down' EXIT; trap 'exit 0' INT TERM; \
	$(COMPOSE) up -d --wait mock && \
	ZITADEL_ISSUER=http://localhost:8080/zitadel \
	ZITADEL_CLIENT_ID=web-example \
	ZITADEL_CLIENT_SECRET=demo-secret \
	ZITADEL_REDIRECT_URL=http://localhost:3000/auth/callback \
	ZITADEL_SECRET=0123456789abcdef0123456789abcdef \
	ZITADEL_SESSION_IDLE=3600 \
	ZITADEL_SESSION_MAX=86400 \
	java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.WebApp
