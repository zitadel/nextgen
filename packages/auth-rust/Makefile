.PHONY: docs

# Writes the API pages to target/doc.
docs:
	RUSTDOCFLAGS="-D warnings" cargo doc --no-deps --all-features -p zitadel-auth -p zitadel-auth-axum -p zitadel-auth-actix
