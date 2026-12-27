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
checker, err := proof.NewHTTPSignatureChecker(senderKeys, time.Now)
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(checker))
```

The checker refuses a signature that was used before. It keeps used signatures in memory. If you run several servers, give them one shared cache with `proof.WithReplayGuard(proof.NewReplayGuard(cache))`.

A token with a `cnf` claim names the key of its owner. The API accepts such a token only with a checker that compares that key, and the signature checker compares the `jkt` value. A checker of your own does this when it implements `proof.ZitadelBindingChecker`.

The signature covers a digest of the body. A `POST`, `PUT` or `PATCH` request has one also when the body is empty. The checker refuses a multipart body.
