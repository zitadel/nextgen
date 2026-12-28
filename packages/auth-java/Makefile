.PHONY: docs spec

# Writes the API pages to core/target/reports/apidocs.
docs:
	mvn -B -q -pl core javadoc:javadoc

# The end-to-end specs. They need Docker.
spec:
	mvn -B -q install -DskipTests
	mvn -B test -f spec/pom.xml
