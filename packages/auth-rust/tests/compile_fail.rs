//! Mistakes that the types prevent.

#[test]
fn the_types_keep_secrets_and_ids_apart() {
    trybuild::TestCases::new().compile_fail("tests/compile_fail/*.rs");
}
