.PHONY: docs install lint build test spec bounds

PACKAGES := . laravel symfony

# Only src and build are shared: phpDocumentor fails on this package's own vendor folder.
# Writes the API pages to build/api, with phpDocumentor in its own container.
docs:
	mkdir -p build
	docker run --rm -v "$(CURDIR)/src:/data/src" -v "$(CURDIR)/build:/data/build" phpdoc/phpdoc:3 -d src -t build/api --cache-folder build/phpdoc

install:
	for package in $(PACKAGES) laravel/examples/web symfony/examples/web; do \
		composer --working-dir="$$package" install --no-interaction --no-progress || exit 1; \
	done

lint: install
	composer format:check
	for package in $(PACKAGES); do composer --working-dir="$$package" lint || exit 1; done

build: install

test: install
	for package in $(PACKAGES); do composer --working-dir="$$package" test || exit 1; done
	$(MAKE) spec
	$(MAKE) bounds

# Runs the specs of every package. Needs the dependencies, which `test` installs first.
spec:
	for package in $(PACKAGES); do composer --working-dir="$$package" spec || exit 1; done

# Tests the lowest and the newest allowed versions in a copy, so the lock files stay as they are.
bounds:
	copy="$$(mktemp -d -p /tmp)" && tar --exclude=vendor --exclude=build --exclude=node_modules -cf - . | tar -xf - -C "$$copy" && \
	for package in $(PACKAGES); do \
		for bound in --prefer-lowest --prefer-stable; do \
			composer --working-dir="$$copy/$$package" update "$$bound" --no-interaction --no-progress && \
			composer --working-dir="$$copy/$$package" test || exit 1; \
		done; \
	done
