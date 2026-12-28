# Stolen token protection

A bound token is worthless without its key.

- DPoP (RFC 9449): set `ZitadelAuthOptions.Dpop` to a signer to send proofs. An API checks them with `ZitadelDPoPChecker` in `proofs`.
- HTTP message signatures (RFC 9421): `ZitadelHttpSignatureChecker`.

```csharp
var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.Cache));
var api = auth.Resource(ZitadelResourceUrl.From("https://api.example.com"), proofs: [checker]);
```

A DPoP key is ES256. For Ed25519 keys, add [EdDSA](../README.md#eddsa).

Use a shared cache with more than one server, or a proof can be used once on each.

Webhooks: `ZitadelWebhookVerifier.VerifyAsync` checks the signature, the age and repeats, and returns the body.
