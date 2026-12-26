---
"@zitadel/testing": minor
---

The test kit signs people in over the sign-in calls, so a test project needs no stored login flow. `authenticatedPage` and `seed.session()` work for every project whose people sign in with a password alone.

**Breaking:** `flowAction`, `flowField`, `clickFlowAction` and `fillFlowField` are now `loginAction`, `loginField`, `clickLoginAction` and `fillLoginField`. The options `flowDefinitionName` and `preset` are gone, and so is `flowId` on the instance handle: your project's user schema decides which methods the login offers.
