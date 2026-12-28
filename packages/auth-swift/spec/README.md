# End-to-end specs

The library and its adapters against the mock OAuth server of
[auth-testdata](../../auth-testdata/navikt/config.json), which each run starts in
Docker:

```sh
swift test
```

`ZITADEL_MOCK_URL` names a mock server that already runs, for a machine where the
tests cannot start a container.
