.PHONY: serve

# The to-do server on port 3002, for your own MCP client.
serve:
	@cd ../.. && mvn -B -q package -DskipTests
	@set -a; . ./.env; set +a; java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.TodoServer
