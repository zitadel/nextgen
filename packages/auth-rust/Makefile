.PHONY: docs lint build test spec

MSRV := $(shell sed -n 's/^rust-version = "\(.*\)"$$/\1/p' Cargo.toml)

# Writes the API pages to target/doc.
docs:
	RUSTDOCFLAGS="-D warnings" cargo doc --no-deps --all-features -p zitadel-auth -p zitadel-auth-axum -p zitadel-auth-actix

lint:
	cargo fmt --all --check
	cargo clippy --workspace --all-targets --all-features -- -D warnings
	cargo machete
	cargo deny check
	cargo hack check --locked --package zitadel-auth --each-feature
	rustup toolchain install $(MSRV) --profile minimal
	cargo +$(MSRV) check --locked --package zitadel-auth --package zitadel-auth-axum --all-features

build:
	cargo build --locked --workspace --all-targets --all-features

test:
	cargo test --workspace --all-features

# Runs the specs, one file for each behaviour, against the mock login server in a container.
spec:
	cargo test --package zitadel-auth --all-features --test spec
