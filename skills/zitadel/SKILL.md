---
name: zitadel
description: >-
  Add, configure, and manage Zitadel authentication in a project. Start here for
  any Zitadel task — it routes to the right skill: `zitadel-add-login` to add
  sign-up and sign-in to an app end to end, the `zitadel` CLI for creating
  projects, config, deploys, and the local server, and the per-framework SDK
  skills for integrating the auth UI into a Next.js, React, Angular, Nuxt, Vue,
  Solid, Svelte, Qwik, SvelteKit, SolidStart, Qwik Router, TanStack Start,
  Astro, or Remix app. Also use to answer questions about Zitadel — its concepts,
  configuration, CLI, SDKs, or API — from the official docs. Use whenever the
  user mentions Zitadel, adding login/registration/sessions, or authentication
  in their app.
---

# Zitadel

This is the entry point for Zitadel work. Zitadel's MCP endpoint
(`/api/v1/mcp` on the server, `https://preview.zitadel.com/api/v1/mcp` for
Zitadel's cloud) serves the skills named below with its tools; an agent
connected to it reads them as `skill://<name>/SKILL.md`. The same set installs
as files with `npx skills add zitadel/nextgen --full-depth`. If a skill named
below is not installed and no endpoint serves it, the set was added without
`--full-depth`: add it again with the flag.

## Route by what you are doing

- **Add sign-up and sign-in to an app**, new or existing → use
  **`zitadel-add-login`**. It asks the user how their users sign in, creates
  the project with `zitadel project create` without the secret reaching you,
  wires the app with the framework's SDK skill, deploys and checks the result.
  For a new app, scaffold it first with the framework's own tool.

- **Create a project, change config, deploy, or run a local Zitadel server** →
  use **`zitadel-cli`**. It drives the `zitadel` CLI (`project create`,
  `deploy`, resource commands, `start`).

- **Integrate the auth UI into an app** → use the SDK skill for that framework:
  - Next.js → **`zitadel-sdk-next`**
  - React (including Vite SPAs and TanStack) → **`zitadel-sdk-react`**
  - Angular → **`zitadel-sdk-angular`**
  - Nuxt → **`zitadel-sdk-nuxt`**
  - Vue → **`zitadel-sdk-vue`**
  - Solid → **`zitadel-sdk-solid`**
  - Svelte → **`zitadel-sdk-svelte`**
  - Qwik → **`zitadel-sdk-qwik`**
  - SvelteKit → **`zitadel-sdk-sveltekit`**
  - Astro → **`zitadel-sdk-astro`**
  - Remix → **`zitadel-sdk-remix`**
  - SolidStart → **`zitadel-sdk-solid-start`**
  - Qwik Router → **`zitadel-sdk-qwik-router`**
  - TanStack Start → **`zitadel-sdk-tanstack-start`**

- **Work with a project through the MCP endpoint's tools** → use
  **`zitadel-project`**.

- **Embed, theme, or drive the `<zitadel-login>` web component directly** → use
  **`zitadel-components`**.

- **Test the app's sign-in, or pages behind it** → use the test kit
  `@zitadel/testing`; **`zitadel-cli`**'s Testing section says when and how.

## The rule that spans all of them

The CLI adds no code to an app. `project create` creates the project and writes
its keys into the app's git-ignored env files; the framework's SDK skill says
what to add to the app's own files, which you merge into what is there. Never
read, print or copy the project secret: the CLI and the app read it from the
files ([Add Zitadel to an existing app](https://preview.zitadel.com/docs/get-started/existing-app.md)).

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
| Get started   | The quickstart, an existing app, and driving the CLI as an agent            |
| Guides        | Local runtime, `deploy`, testing, social sign-in, login design and copy     |
| Concepts      | Projects, teams, users, config as code, flows, schemas, sessions, databases |
| SDKs          | One page per framework SDK, the SDK proxy, the API client, components       |
| CLI reference | Every `zitadel` command with its flags and examples, by command group       |
| API reference | Every REST endpoint, grouped by resource                                    |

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
check its README and TypeScript types, or the CLI's own `--help` output, and
tell the user when the docs are out of step with what you found.
