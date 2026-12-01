---
"@zitadel/components": patch
---

`<zitadel-logout>` no longer shows an empty avatar with a Sign out button while the session loads, when nobody is signed in, or after signing out without a `post-sign-out-url`; a projected `<template>` likewise appears only once someone is signed in and is removed after signing out in place.
