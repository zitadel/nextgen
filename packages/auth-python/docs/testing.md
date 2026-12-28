# Testing

The package `zitadel_auth.testkit` has fakes. Import it in tests only.

```python
issuer = ZitadelFakeIssuer()
auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=issuer, clock=issuer.clock))
issuer.log_in(ZitadelFakeUser("ada").with_role("admin"))
token = issuer.token({"aud": ["https://api.example.com"]})
request = ZitadelFakeUser("ada").request("GET", "/", issuer.clock)
```

## Contract tests

Most interfaces have a contract kit. Each kit is a list of named cases. Run them against your own implementation.

```python
@pytest.mark.parametrize("case", contracts.cache_contract(MyCache), ids=lambda c: c.name)
def test_my_cache(case):
    case.run()
```

`zitadel_auth.client.testkit` has `registration_contract` and `token_store_contract`.
