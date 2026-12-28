.PHONY: install build test lint format analyze typecheck audit docs clean examples examples-run

install:
	bundle install --quiet

build: install

test: install
	bundle exec rake test

lint: install
	bundle exec rubocop --format simple --fail-fast

format: install
	bundle exec rubocop -A

analyze: install
	bundle exec steep check

typecheck: analyze

# Fails when a locked gem has a known vulnerability.
audit: install
	bundle exec bundle-audit check --update

docs: install
	bundle exec yard doc --output-dir .out/docs --fail-on-warning

clean:
	rm -rf .bundle vendor doc .out .yardoc

# Checks the syntax of every file under examples and type-checks the directory with the
# Steepfile's examples target.
examples: install
	find examples -name '*.rb' -print0 | xargs -0 -n1 ruby -wc
	bundle exec steep check --group=examples

examples-run: examples
	ZITADEL_NEXT_GEN_BASE_URL="$(API_BASE_URL)" ZITADEL_NEXT_GEN_TOKEN=placeholder bundle exec ruby -Ilib examples/quickstart.rb
