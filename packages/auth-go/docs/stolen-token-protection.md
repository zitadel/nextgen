# Stolen token protection

A signature on the request proves that the sender has a private key (RFC 9421). A stolen token is then not enough.

The sender signs each request.

```go
sender, err := proof.NewHTTPSignatureSender(signer)
if err != nil {
	return err
}
client := token.Client(source, token.WithProof(sender))
```

The API checks the signature.

```go
checker, err := proof.NewHTTPSignatureChecker(senderKeys, time.Now, proof.WithReplayGuard(proof.NewReplayGuard(a.Services().Cache)))
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(checker))
```
