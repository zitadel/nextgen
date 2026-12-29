.PHONY: lint build test

lint:
	./gradlew --no-daemon ktfmtCheck detekt

build:
	./gradlew --no-daemon build -x test

test:
	./gradlew --no-daemon check
