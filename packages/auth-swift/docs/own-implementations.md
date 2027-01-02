# Own implementations

Each port has a contract of cases in `ZitadelAuthTestKit`. A case has a `name` and a `run` that throws when a rule is broken.

```swift
import Testing
import ZitadelAuth
import ZitadelAuthTestKit

for contract in zitadelCacheContract({ try ZitadelMemoryCache() }) {
    try await contract.run()
}
```

| Port | Contract |
| --- | --- |
| `ZitadelCache`, `ZitadelLocker`, `ZitadelClock` | `zitadelCacheContract`, `zitadelLockerContract`, `zitadelClockContract` |
| `ZitadelUserSessionSource`, `ZitadelUserSessionStore`, `ZitadelSessionIndex` | `zitadelUserSessionSourceContract`, `zitadelUserSessionStoreContract`, `zitadelSessionIndexContract` |
| `ZitadelTokenSource`, `ZitadelTokenVerifier`, `ZitadelGrant` | `zitadelTokenSourceContract`, `zitadelTokenVerifierContract`, `zitadelGrantContract` |
| `ZitadelSigner`, `ZitadelDecrypter`, `ZitadelAlgorithm` | `zitadelSignerContract`, `zitadelDecrypterContract`, `zitadelAlgorithmContract` |
| `ZitadelCredential`, `ZitadelProofSender`, `ZitadelProofChecker` | `zitadelCredentialContract`, `zitadelProofSenderContract`, `zitadelProofCheckerContract` |
| `ZitadelAuthorizeStep`, `ZitadelLoginHook`, `ZitadelLogoutReceiver` | `zitadelAuthorizeStepContract`, `zitadelLoginHookContract`, `zitadelLogoutReceiverContract` |
| `ZitadelDecider`, `ZitadelGuardInterface`, `ZitadelDialect` | `zitadelDeciderContract`, `zitadelGuardContract`, `zitadelDialectContract` |
| `ZitadelTokenStore`, `ZitadelRegistration` | `zitadelTokenStoreContract`, `zitadelRegistrationContract` |

A cache has `addWithinLimit(key, lifeSeconds:, quota:)`, where the quota names the `owner` and the `limit`. It answers `added`, `present` or `overLimit`. A shared store must remove expired keys of the owner, look for the key, count and add in one atomic step, for example in one script or one transaction. A key that is present answers `present`, also at the limit. Never remove an unexpired key to make room.

A `ZitadelHttpClient` of your own must not follow redirects and needs a time limit. Pass your part to `ZitadelAuthOptions`, for example `services`, `decider`, `dialect` or `credential`.
