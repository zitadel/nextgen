.PHONY: docs

# Only src and build are shared: phpDocumentor fails on this package's own vendor folder.
# Writes the API pages to build/api, with phpDocumentor in its own container.
docs:
	mkdir -p build
	docker run --rm -v "$(CURDIR)/src:/data/src" -v "$(CURDIR)/build:/data/build" phpdoc/phpdoc:3 -d src -t build/api --cache-folder build/phpdoc
