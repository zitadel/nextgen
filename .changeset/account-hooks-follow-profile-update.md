---
"@zitadel/sdk-core": patch
---

The account hooks now read again when the page publishes a profile update, as they already did on sign-out. Before, a profile saved in a `<zitadel-my-*>` section left the hooks showing the old value until the next reload. See https://preview.zitadel.com/docs/sdks/my-profile.
