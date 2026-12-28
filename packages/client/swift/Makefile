.PHONY: all install build test format lint analyze analyse docs clean build-ios

# Warnings are errors in this package's own debug builds; see Package.swift.
export SWIFT_SDK_STRICT_WARNINGS = 1

all: build

install:
	swift package resolve

build:
	swift build -Xswiftc -warnings-as-errors

test:
	mkdir -p .out/reports
	swift test --parallel --enable-code-coverage --xunit-output .out/reports/junit.xml
	cp $$(swift test --show-codecov-path 2>/dev/null) .out/coverage.xml 2>/dev/null || true

format:
	swift format --recursive --in-place Sources Tests

lint:
	swift format lint --recursive --strict Sources Tests
	swiftlint lint --strict --config .swiftlint.yml

build-ios:
	xcodebuild build -scheme ZitadelClient -destination "generic/platform=iOS Simulator" -quiet

analyze:
	swift build -Xswiftc -warnings-as-errors -Xswiftc -strict-concurrency=complete

analyse: analyze

docs:
	mkdir -p .out/docs
	swift package --allow-writing-to-directory .out/docs \
		generate-documentation \
		--target ZitadelClient \
		--output-path .out/docs \
		--transform-for-static-hosting \
		--warnings-as-errors

clean:
	swift package clean
