# auth-rust

The Rust library `zitadel-auth`, and `zitadel-auth-actix` in `actix/`. The toolchain is pinned in
`rust-toolchain.toml`.

- Related types share one file, with their unit tests at the end of the same file.
- Each public type starts with `Zitadel` and is re-exported at the crate root in `src/lib.rs`.
- Do not add a feature, a module or a type without working code behind it.
- A test against a login server goes to `tests/it`, in the file of the area that it tests.
- A test of what an application sees goes to `tests/spec`. The file names are the shared names in
  `../auth-testdata/parity.json`, which `tests/parity.rs` compares. After a wanted change of the
  public names, run `PARITY_UPDATE=1 cargo test --all-features --test parity`.
- Before a change is done, run `cargo fmt --all --check`,
  `cargo clippy --workspace --all-targets --all-features -- -D warnings`,
  `cargo clippy --no-default-features -- -D warnings` and
  `cargo test --workspace --all-features`.
