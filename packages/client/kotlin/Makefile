.PHONY: install build test clean format lint analyze docs examples examples-run

# Gradle fetches the dependencies when it resolves them, so this only resolves them.
install:
	gradle dependencies --console=plain -q

build:
	gradle build

test:
	gradle test koverXmlReport

clean:
	gradle clean

format:
	gradle ktlintFormat

lint:
	gradle ktlintCheck detekt

analyze:
	gradle detekt

docs:
	gradle dokkaGenerate

# src/examples/kotlin is a jvmTest source root, so compileTestKotlinJvm builds every file under examples.
examples:
	gradle compileTestKotlinJvm --console=plain

examples-run: examples
	ZITADEL_NEXT_GEN_BASE_URL="$(API_BASE_URL)" ZITADEL_NEXT_GEN_TOKEN=placeholder gradle runQuickstart --console=plain -q
