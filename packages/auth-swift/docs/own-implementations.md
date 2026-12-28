# Own implementations

| Protocol | Replaces |
| --- | --- |
| `ZitadelHttpClient` | the transport; it must not follow redirects and needs a time limit |
| `ZitadelCache`, `ZitadelLocker` | shared cache and one renewal at a time across servers |
| `ZitadelUserSessionSource`, `ZitadelUserSessionStore`, `ZitadelSessionIndex` | sessions |
| `ZitadelDecider` | permission questions |
| `ZitadelSigner`, `ZitadelDecrypter`, `ZitadelAlgorithm` | keys |
| `ZitadelProofSender`, `ZitadelProofChecker` | proofs |
| `ZitadelGuardInterface` | guards |

Check each with its contract function of the test kit.
