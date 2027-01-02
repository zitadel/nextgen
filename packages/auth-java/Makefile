.PHONY: docs spec lint build test

# Writes the API pages to core/target/reports/apidocs.
docs:
	mvn -B -q -pl core javadoc:javadoc

# The end-to-end specs. They need Docker.
spec:
	mvn -B -q install -DskipTests
	mvn -B test -f spec/pom.xml

lint:
	java core/src/test/java/com/zitadel/auth/FormatCheck.java

build:
	mvn -B package -DskipTests

test:
	mvn -B verify
	$(MAKE) spec
