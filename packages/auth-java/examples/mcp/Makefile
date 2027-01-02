.PHONY: serve

serve:
	@cd ../.. && mvn -B -q package -DskipTests
	@set -a; . ./.env; set +a; java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.TodoServer
