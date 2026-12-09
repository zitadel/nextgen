---
name: zitadel
description: >-
  Add, configure, and manage Zitadel authentication in a project. Start here for
  any Zitadel task — it routes to the right skill: the Zitadel MCP server for
  creating projects and changing how their users sign in, and the
  per-framework SDK skills for integrating the auth UI into a Next.js, React,
  Angular, Nuxt, Vue, Solid, Svelte, Qwik, SvelteKit, SolidStart, Qwik Router, or
  TanStack Start app. Also use to answer questions
  about Zitadel — its concepts, configuration, MCP server, SDKs, or API — from the
  official docs. Use whenever the user mentions Zitadel, adding
  login/registration/sessions, or authentication in their app.
---

# Zitadel

This is the entry point for Zitadel work. The Zitadel MCP server
(`https://preview.zitadel.com/api/v1/mcp`, or `/api/v1/mcp` on a local server)
serves its own skills as resources (`skill://<name>/SKILL.md`): read those for
anything that creates or changes a project. The per-framework SDK skills
install with `npx skills add zitadel/nextgen --full-depth`; this router points
you at the right one for the task.

## Route by what you are doing

- **Create a project, add sign-up and sign-in to an app, or change how its
  users sign in** → use the **Zitadel MCP server**. If it is not connected, ask
  the person to add it (`claude mcp add --transport http zitadel
  https://preview.zitadel.com/api/v1/mcp`) and sign in. Start with its
  `zitadel-project` skill, then the framework's (`zitadel-nextjs` for Next.js);
  the login config (`getLoginConfig`, `applyLoginConfig`) is live as soon as
  it is applied, with no deploy step.

- **Integrate the auth UI into an app** → use the SDK skill for that framework.
  The SDK skills still open with `npx @zitadel/cli@latest setup` and other
  `zitadel` commands: skip those steps. The MCP server creates the project,
  allows the origin and applies the login config; take the SDK skill's
  package, provider, routes and component steps only. For Next.js, follow
  the MCP server's `zitadel-nextjs` skill first.
  - Next.js → **`zitadel-sdk-next`**
  - React (including Vite SPAs and TanStack) → **`zitadel-sdk-react`**
  - Angular → **`zitadel-sdk-angular`**
  - Nuxt → **`zitadel-sdk-nuxt`**
  - Vue → **`zitadel-sdk-vue`**
  - Solid → **`zitadel-sdk-solid`**
  - Svelte → **`zitadel-sdk-svelte`**
  - Qwik → **`zitadel-sdk-qwik`**
  - SvelteKit → **`zitadel-sdk-sveltekit`**
  - SolidStart → **`zitadel-sdk-solid-start`**
  - Qwik Router → **`zitadel-sdk-qwik-router`**
  - TanStack Start → **`zitadel-sdk-tanstack-start`**

- **Embed, theme, or drive the `<zitadel-login>` web component directly** → use
  **`zitadel-components`**.

- **Test the app's sign-in, or pages behind it** → use the test kit
  `@zitadel/testing`; its README says when and how.

## The rule that spans all of them

The MCP server creates the project and allows the app's origin; the SDK skill
wires the app. Install `@zitadel/sdk-<framework>@latest`, configure it with the
project's id and, on the server side only, its secret, add the
provider/guard/routes, and drop in the login component.

Each skill points you at the package's real README and TypeScript types for exact
APIs — read those rather than guessing, since they move with the package version.

## Zitadel documentation

The Zitadel docs cover what these skills do not: what each concept means and
how the pieces fit together. Read them to answer a question about Zitadel, to
understand a term or error before acting on it, or to check a claim you are not
sure of. Do not answer Zitadel questions from memory or training data; the
product is in preview and changes quickly.

The docs are organised into these sections:

| Section       | What it covers                                                              |
| ------------- | --------------------------------------------------------------------------- |
| Get started   | The quickstart and an existing app                                          |
| Guides        | Local runtime, testing, social sign-in, login design and copy               |
| Concepts      | Projects, teams, users, config as code, flows, schemas, sessions, databases |
| SDKs          | One page per framework SDK, the SDK proxy, the API client, components       |
| API reference | Every endpoint your app or backend calls at runtime, grouped by resource    |

### Finding the right page

Look the page up before you fetch it — don't guess URLs. The index lists every
page's Markdown URL with a one-line description:

```
https://preview.zitadel.com/docs/llms.txt
```

Links in the index are relative to the docs site, so prefix them with
`https://preview.zitadel.com`. Fetch only the pages you need. Do not
fetch `llms-full.txt`: it is the whole site in one file and costs far more
context than the one or two pages a question needs.

### Fetching a page as Markdown

The index's links are already the Markdown. For a page URL from elsewhere, add
`.md` to get it as Markdown instead of HTML, for example
`https://preview.zitadel.com/docs/concepts/databases.md`.

### How far to trust the docs

The docs are written for the latest Zitadel release and are a good guide to how
Zitadel works, but they can lag behind or run ahead of the version the user has
installed: a flag, option, or field may have been renamed, added, or removed.
When the docs and the installed package disagree, the installed package wins —
check its README and TypeScript types, or the MCP server's tool descriptions, and
tell the user when the docs are out of step with what you found.
