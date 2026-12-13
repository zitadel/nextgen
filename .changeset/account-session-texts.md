---
"@zitadel/components": minor
"@zitadel/sdk-core": minor
"@zitadel/sdk-react": minor
"@zitadel/sdk-vue": minor
"@zitadel/sdk-svelte": minor
"@zitadel/sdk-solid": minor
"@zitadel/sdk-qwik": minor
"@zitadel/sdk-angular": minor
---

The card of `<zitadel-session>` takes its heading and its sign-out label from the locale dictionary of the language set by `lang`, and `locales` can override them. An explicit `heading` or `logout-label` still wins over the translation. The default texts are translated into German and Italian. The messages that say loading the session or signing out failed follow the same language, in `<zitadel-logout>` too. See https://preview.zitadel.com/docs/sdks/components.
