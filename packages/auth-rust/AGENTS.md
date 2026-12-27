# auth-rust

The Rust library `zitadel-auth`, `zitadel-auth-axum` in `axum/` and `zitadel-auth-actix` in
`actix/`. The toolchain is pinned in `rust-toolchain.toml`.

Supported frameworks: `tower` is built in, and axum and Actix Web have their own crates.

- Code that every `tower` server can use stays in `zitadel-auth`, also MCP and telemetry.
- Code for one framework goes into its own crate. The main crate has no dependency on a
  framework, except as a `dev-dependency` for documents and specs.
- `examples/` shows the main crate alone, on `tower` and `hyper`. Each framework crate has its own
  `README.md`, `SKILL.md` and exactly one example, `examples/web`, with a `make serve` target.

- A module is a folder with `mod.rs` and files of related types. Each file has its unit tests in
  `<file>_test.rs`, declared in it with `#[cfg(test)] #[path = "<file>_test.rs"]`.
- The modules, files and test case names are those of `../auth-testdata/layout.json`, and are the
  same in all libraries. Add a file or a unit test there first.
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
