# @zitadel/config

Versioned Zitadel login config schemas and defaults: the shapes of the schemas,
flow definitions, policies and branding a login config holds, and the defaults
a new project starts with.

## What's in here

| Import                                             | What it carries                                                                                               |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| `@zitadel/config/schemas`                          | Zod schemas for the login config documents (`schemaConfigSchema`, `flowConfigSchema`, `brandingConfigSchema`) |
| `@zitadel/config/application-presets`              | Application presets (`webApplication`, `APPLICATION_PRESETS`); runs in the browser                            |
| `@zitadel/config/branding-url`                     | Canonical loopback HTTP URL predicate shared by config and browser render gates                               |
| `@zitadel/config/branding-contrast`                | Contrast pairs, thresholds and measurement for a branding palette                                             |
| `@zitadel/config/css-color`                        | Resolves the colour forms a branding palette accepts to sRGB                                                  |
| `@zitadel/config/validate`                         | Validation entry points for login config documents                                                            |
| `@zitadel/config/normalize`                        | Normalization used to compare documents against server state                                                  |
| `@zitadel/config/defaults`                         | The versioned default user schema, login flow, and branding designs                                           |
| `@zitadel/config/meta-schemas`                     | The JSON meta-schemas the defaults pin                                                                        |
| `@zitadel/config/template`                         | Liquid template helpers                                                                                       |
| `@zitadel/config/defaults/default-login.json`      | The default login flow — the authority for flow step shape                                                    |
| `@zitadel/config/defaults/default-human-user.json` | The default user schema                                                                                       |

## The customer-facing part

A project's login config holds these documents. An agent reads it with
`getLoginConfig` and changes it with `applyLoginConfig` through the Zitadel MCP
server; each change is live when the call returns, and `undoLoginConfig` goes
back one.

## Node-only bootstrap documents

`@zitadel/config/bootstrap-user` exports `bootstrapUserDocument`, used by
hosted-cloud setup. Pass `email`, `password`, `user_id`, `team_id`,
`project_id` and `schema_url`; the returned document contains a salted password
hash and no plaintext password. This entry uses Node crypto and ships directly,
so setup scripts need no build step. Keep it out of browser bundles.
