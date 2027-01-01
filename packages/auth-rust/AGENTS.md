# auth-rust

The Rust library `zitadel-auth`, `zitadel-auth-axum` in `axum/` and `zitadel-auth-actix` in
`actix/`. The toolchain is pinned in `rust-toolchain.toml`.

Supported frameworks: `tower` is built in, and axum and Actix Web have their own crates.

- Code that every `tower` server can use stays in `zitadel-auth`, also MCP and telemetry.
- Code for one framework goes into its own crate. Warp, Rocket, Poem and Salvo are the exception:
  their modules are behind the optional features `warp`, `rocket`, `poem` and `salvo`, so the
  default build depends on none of them.
- `examples/` shows the main crate alone, on `tower` and `hyper`. `examples/poem.rs` and
  `examples/salvo.rs` are the examples of the Poem and Salvo adapters, built with their features.
  Each framework crate has its own `README.md`, `SKILL.md` and exactly one example, `examples/web`,
  with a `make serve` target.

- A module is a folder with `mod.rs` and files of related types. Each file has its unit tests in
  `<file>_test.rs`, declared in it with `#[cfg(test)] #[path = "<file>_test.rs"]`.
- Each public type starts with `Zitadel` and is re-exported at the crate root in `src/lib.rs`.
- Do not add a feature, a module or a type without working code behind it.
- A test against a login server goes to `tests/it`, in the file of the area that it tests.
- A test of what an application sees goes to `tests/spec`. The spec file names and the public names
  are listed in `tests/parity.rs`; update its tables when a name changes.
- Before a change is done, run `cargo fmt --all --check`,
  `cargo clippy --workspace --all-targets --all-features -- -D warnings`,
  `cargo clippy --no-default-features -- -D warnings` and
  `cargo test --workspace --all-features`.

## Dev container

- `turbo run lint build test --filter=@zitadel/auth-rust` runs the `make` targets of those names in
  `.devcontainer/`, as CI does; it needs Docker.
- Add a new check to a `make` target and a new tool to `.devcontainer/`, never to a workflow.
