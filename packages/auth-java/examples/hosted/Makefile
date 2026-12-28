.PHONY: serve

# Starts the application on http://localhost:3000 with the values of .env.
serve:
	@cd ../.. && mvn -B -q package -DskipTests
	@set -a; . ./.env; set +a; java -cp "target/classes:target/dependency/*" com.zitadel.auth.example.Hosted
