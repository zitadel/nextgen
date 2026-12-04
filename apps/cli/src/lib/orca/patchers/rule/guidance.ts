/**
 * Scaffolded guidance for humans (`README.md`) and agents (`AGENTS.md`):
 * the golden journey from a fresh scaffold to a customized, published
 * login — so the project explains its own next step without the docs
 * site. Both files are edited via a marker-fenced managed section, so
 * setup never clobbers what a developer (or another tool) wrote and a
 * rerun replaces only its own section.
 */
import { PROXY_PATH } from "@/lib/orca/patchers/rule/proxy";
import type { PatchContext } from "@/lib/orca/patchers/types";
import { Spelling } from "@/lib/suggestion";
import { MCP_CONFIG_FILE, MCP_SERVER_NAME, mcpEndpointOf } from "./mcp-client";

const MARKER_BEGIN = "<!-- zitadel:guidance:begin -->";
const MARKER_END = "<!-- zitadel:guidance:end -->";

/**
 * Insert or replace the managed guidance section in `source`. A missing
 * file becomes `header` + section; an existing section (marker pair) is
 * replaced in place; anything else gets the section appended. Pure and
 * idempotent — the file-writer skips the write when output equals input.
 */
export function upsertGuidanceSection(
  source: string | undefined,
  section: string,
  header: string,
): string {
  const block = `${MARKER_BEGIN}\n${section}\n${MARKER_END}\n`;
  if (source === undefined || source.trim() === "") {
    return `${header}${block}`;
  }
  const begin = source.indexOf(MARKER_BEGIN);
  const end = source.indexOf(MARKER_END);
  if (begin !== -1 && end > begin) {
    return `${source.slice(0, begin)}${block}${source.slice(end + MARKER_END.length).replace(/^\n/, "")}`;
  }
  return `${source.replace(/\n*$/, "\n\n")}${block}`;
}

/**
 * Remove the managed guidance section (markers inclusive) from `source` —
 * the inverse of {@link upsertGuidanceSection}, for `eject`. Content outside
 * the markers is preserved byte-for-byte; a missing or malformed marker pair
 * returns `source` unchanged.
 */
export function removeGuidanceSection(source: string): string {
  const begin = source.indexOf(MARKER_BEGIN);
  const end = source.indexOf(MARKER_END);
  if (begin === -1 || end <= begin) {
    return source;
  }
  return `${source.slice(0, begin)}${source.slice(end + MARKER_END.length).replace(/^\n/, "")}`;
}

/** The agent-facing golden path, written into `AGENTS.md`. */
export function agentsGuidanceSection(ctx: PatchContext): string {
  const deployDryRun = Spelling.at(ctx.cliVersion).command("deploy --dry-run");
  const deploy = Spelling.at(ctx.cliVersion).command("deploy");
  const movePort = movePortCommand(ctx);
  // WebAuthn ceremonies need an OS-level authenticator, so an agent driving
  // an automated browser stalls on the primary action of a passkey-first
  // flow unless told how to verify around it.
  const passkeyVerifyNote =
    ctx.preset === "passkey-first"
      ? " Agents: automated browsers can't complete passkey ceremonies — verify the loop via the email/password fallback actions, or attach a CDP WebAuthn virtual authenticator."
      : "";
  // JSX typing is a Next/React concern; other frameworks type the elements
  // through their own SDK wrappers, so the pointer would be misleading there.
  const jsxTypesNote =
    ctx.framework.id === "next"
      ? " React JSX types for the `<zitadel-*>` elements ship with the SDK — `custom-elements.d.ts` references `@zitadel/sdk-next/jsx`."
      : "";
  // Describe the posture the pages were actually emitted with (ADR 044), so
  // the guidance never claims full-page chrome an embedded card doesn't have.
  const presentationParagraph =
    ctx.posture === "widget"
      ? 'Presentation, by contrast, is edited in the generated pages: this app pre-dates setup, so they embed the sign-in widgets as `variant="widget"` cards (with `theme="auto"`) inside your existing layout; switch to `variant="page"` for the widget\'s own full-page chrome, and set `theme` (`light` | `dark` | `auto`) to pick the color scheme — `auto` follows the OS `prefers-color-scheme`, not this app\'s own theme, so pin `light` or `dark` when the app fixes its scheme.'
      : 'Presentation, by contrast, is edited in the generated pages: they pin the sign-in widgets to `variant="page"` (full-page chrome); switch to `variant="widget"` to embed a card inside your own layout, and set `theme` (`light` | `dark` | `auto`) to pick the color scheme — `auto` follows the OS `prefers-color-scheme`, not this app\'s own theme, so pin `light` or `dark` when the app fixes its scheme.';
  // The stable tokens and the forwarded parts are the embedding levers, and
  // they live nowhere an integrator would otherwise look (component source).
  // The docs list their names, so this points there instead of keeping a
  // copy that drifts. The docs host's home is `DocsOrigin` in
  // apps/api/api/client/client.go, whose test fails when this link drifts.
  const themingParagraph =
    "Theming the widgets from your app: two hooks in your own stylesheet reach into their shadow DOM — the stable `--zl-*` design tokens, set on the element, and the parts `<zitadel-login>` forwards from its inner components as `zitadel-login::part(<atom>-<part>)` (the `card` part of `zl-card` is `zitadel-login::part(card-card)`). Both are listed under \"Style the login from your app\" in https://preview.zitadel.com/docs/guides/customize-design#style-the-login-from-your-app; any other `--zl-*` variable is internal. When your page already carries the heading, set the `suppress-header` attribute on `<zitadel-login>` / `<zitadel-session>` (SDK wrappers: `suppressHeader`) to visually hide the widget's own heading block — it stays in the accessibility tree. The login moves between sign-in and sign-up by itself (its own switch link, and an email it does or does not know), so a heading of your own must follow its `zitadel-flow-step` event, which the SDK wrappers forward: `step.purpose` is `login` while it signs in and `register` while it signs up. When it switches without being asked, the login tells the visitor why itself. To only reword the widget's heading, pass `locales` instead. Page layout around the widget (split screens, hero panes, marketing copy) is your app's code, not a Zitadel template.";
  // The app's own chrome (header nav, account menus) needs a session read of
  // its own — the widgets render their surfaces but never tell the host page
  // whether someone is signed in. Name the framework's supported read path;
  // the contract details live with each helper's own docs.
  //
  // Every hook takes no arguments: it reads the project and proxy path that
  // `configureZitadel()` set up in the page. So each entry also says where
  // that call happens in the scaffold, and where to add it when the scaffold
  // only makes it on its widget pages.
  const SESSION_HOOKS: Record<string, { hook: string; pkg: string; configure: string }> = {
    react: {
      hook: "useSession",
      pkg: "@zitadel/sdk-react",
      configure: scaffoldConfigures("`src/App.tsx` calls it at module scope"),
    },
    vue: {
      hook: "useSession",
      pkg: "@zitadel/sdk-vue",
      configure: scaffoldConfigures("`src/App.vue` calls it in its `<script setup>`"),
    },
    svelte: {
      hook: "zitadelSession",
      pkg: "@zitadel/sdk-svelte",
      configure: scaffoldConfigures("`src/App.svelte` calls it in its `<script>`"),
    },
    solid: {
      hook: "createSession",
      pkg: "@zitadel/sdk-solid",
      configure: scaffoldConfigures("`src/App.tsx` calls it at module scope"),
    },
    angular: {
      hook: "injectSession",
      pkg: "@zitadel/sdk-angular",
      configure: scaffoldConfigures("root component `src/app/app.ts` calls it when it is created"),
    },
    qwik: {
      hook: "useSession",
      pkg: "@zitadel/sdk-qwik",
      configure: scaffoldConfigures("`src/app.tsx` calls it at module scope"),
    },
    "tanstack-start": {
      hook: "useSession",
      pkg: "@zitadel/sdk-tanstack-start/components",
      configure: configureOnEveryPage(
        "only in its login, register and profile routes",
        "import.meta.env.VITE_ZITADEL_PROJECT_ID",
        "@zitadel/sdk-tanstack-start/client",
      ),
    },
    sveltekit: {
      hook: "zitadelSession",
      pkg: "@zitadel/sdk-sveltekit/components",
      configure: configureOnEveryPage(
        "only in its login, register and profile pages",
        "import.meta.env.VITE_ZITADEL_PROJECT_ID",
        "@zitadel/sdk-sveltekit/client",
      ),
    },
    "solid-start": {
      hook: "createSession",
      pkg: "@zitadel/sdk-solid-start/components",
      configure: `${configureOnEveryPage(
        "in none of its routes (its widget routes pass `projectId` and `proxyPath` as props instead)",
        "import.meta.env.VITE_ZITADEL_PROJECT_ID",
        "@zitadel/sdk-solid-start/client",
      )} Load the component that calls \`createSession()\` with \`clientOnly\`, as the scaffolded routes load the widgets, because \`@zitadel/sdk-solid-start/components\` registers custom elements when it is imported.`,
    },
    "qwik-router": {
      hook: "useSession",
      pkg: "@zitadel/sdk-qwik-router/components",
      configure: `The scaffold calls \`configureZitadel()\` only in its login, register and profile routes, and a resumed Qwik page never runs module-scope code in the browser, so a module-scope call does not configure the hook and a header would stay at \`session.no_project\`: in the component that renders the header, call \`configureZitadel({ projectId: import.meta.env.PUBLIC_ZITADEL_PROJECT_ID, proxyPath: "${PROXY_PATH}" })\` from \`@zitadel/sdk-qwik-router/client\` inside \`useVisibleTask$(() => { ... }, { strategy: "document-ready" })\`. The hook reads again by itself once that call runs.`,
    },
  };
  const sessionHookParagraph = (id: string): string | undefined => {
    const entry = SESSION_HOOKS[id];
    if (entry === undefined) {
      return undefined;
    }
    return `Your app's own chrome (header navigation, account menus) reads session state with the \`${entry.hook}()\` hook from \`${entry.pkg}\`. ${HOOK_READS} ${HOOK_GUARDS} ${entry.configure} ${HOOK_STATUS} ${HOOK_FRESHNESS}`;
  };
  const sessionStateParagraph =
    ctx.framework.id === "next"
      ? `Your app's own chrome (header navigation, account menus) reads session state with the \`useSession()\` hook from \`@zitadel/sdk-next/components\`. ${HOOK_READS} ${HOOK_GUARDS} ${configureOnEveryPage(
          "only inside its widgets' dynamic imports",
          'process.env.NEXT_PUBLIC_ZITADEL_PROJECT_ID ?? ""',
          "@zitadel/sdk-next/components",
          "client module",
        )} ${HOOK_STATUS} In Server Components, \`getAuth()\` from \`@zitadel/sdk-next/server\` works too, on every page: the request boundary's \`matcher\` covers every route, which also makes \`protectedRoutes\` the one list of routes that need a sign-in (a protected route that a narrower \`matcher\` leaves out stays public). ${HOOK_FRESHNESS}`
      : ctx.framework.id === "nuxt"
        ? "Your app's own chrome (header navigation, account menus) reads session state with the auto-imported `useAuth()` composable — seeded from the server on every render by the scaffolded auth plugin. Sign-in and sign-out navigate (`post-sign-in-url` / `post-sign-out-url`), so the state is fresh on every page load."
        : (sessionHookParagraph(ctx.framework.id) ??
          'Your app\'s own chrome (header navigation, account menus) can read session state from the same-origin `/__nextgen/api/v1/sessions/me?project_id=<project id>`, naming the project id the app passes to `configureZitadel()` — the same server-answered read the session card performs. Fetch with `credentials: "include"`, `cache: "no-store"`, and `Accept: application/json`; treat 200 as signed-in only with a non-empty `user_id` and that `project_id`, and signed-out only for the canonical error envelope `401/auth.unauthorized`, `403/sess.project_mismatch` (a session of another project on the same host, such as the console\'s on localhost) or `404/sess.not_found`. Any other response is unknown/error, never signed-out. Sign-in and sign-out navigate (`post-sign-in-url` / `post-sign-out-url`), so chrome re-reads on the next page load.');
  // Where sign-in lands is otherwise only in the SDK's type comments, so an
  // app that protects a checkout cannot tell whether the visitor returns to it.
  const returnPathParagraph =
    "After sign-in the login goes to the path in its page's `?next=` parameter, ahead of `post-sign-in-url`, so a visitor a protected route sent to sign in lands back on that route; a page of your own can read `next` to tell them why they must sign in. Set `force-post-sign-in-url` (SDK wrappers: `forcePostSignInUrl`) on a login whose page uses `next` for something else.";
  // The endpoint is the server's, so a project on the mock server has none.
  const endpoint = mcpEndpointOf(ctx.server);
  const mcpParagraph =
    endpoint === undefined
      ? ""
      : `\n\nAn MCP client started in this directory is connected to the project through \`${MCP_CONFIG_FILE}\`, as the server \`${MCP_SERVER_NAME}\`: the server's endpoint ${endpoint}, which offers each operation of the API as a tool and asks the person before a call that deletes, revokes, rolls back or deploys. Claude Code reads the project secret from \`.zitadel/secret\` through the file's \`headersHelper\`, once you trust the folder; the Copilot agent in VS Code sends \`ZITADEL_PROJECT_SECRET\` from the environment it was started in. With a shell, the CLI does the same work and costs the context less.`;
  return `## Authentication (Zitadel)

This app's login is managed by Zitadel. Local config is the source of truth for what the login collects and how sign-in works (step 3 below). The app files setup generated are yours to change, from the pages to the request boundary that protects routes in a server-rendered app: \`doctor\` reports a file you changed as \`edited\`, or as \`adopted\` once you delete its \`zitadel-cli: managed-file\` comment, and \`doctor --fix\` restores only a missing file, never one you changed.

The golden path:

1. Start the dev server and open ${ctx.issuer}/register to create the first user — **exactly this origin, not 127.0.0.1**. Passkeys and the origin allowlist are bound to it. Returning users sign in at /login. (Freshly scaffolded apps also redirect / to /login; pre-existing apps keep their homepage.)
   - Port taken (\`EADDRINUSE\`) or another port wanted: run \`${movePort}\`. It moves the dev script or dev-server config, \`ZITADEL_ISSUER\` and the project's allowed origin together; changing only one of them breaks sign-in.
2. Prove the loop in a real browser: register a user → sign out → sign in → /profile shows signed in.${passkeyVerifyNote}
3. Customize by editing local config:
   - \`.zitadel/schemas/*.json\` — what a user is (fields, required, auth methods). See \`.zitadel/schemas/README.md\`.
   - \`.zitadel/flows/*.json\` — which screen collects which field/credential and how steps transition. See \`.zitadel/flows/README.md\`.
4. Preview, then publish:
   - \`${deployDryRun}\`
   - \`${deploy}\`
   - Agents: run both with \`--non-interactive\`; the publish also needs \`-m "<why this release changes>"\`, because a non-interactive \`deploy\` requires a message (\`--dry-run\` is exempt). \`deploy --dry-run\` validates flow invariants with the server's own rules and prints the diff **before** anything uploads — fix what it reports and re-run. Leave \`--json\` off the dry run to see that diff: its envelope carries only what would be published.

${presentationParagraph}${jsxTypesNote}

${themingParagraph}

${sessionStateParagraph}

${returnPathParagraph}${mcpParagraph}

Machine-readable dialect (read these before authoring flow or schema edits):

- \`zitadel.json\` carries \`"$schema": "./.zitadel/meta/project.json"\`, the schema of the project configuration.
- Flow files carry \`"$schema": "../meta/flow-definition.json"\` — the flow dialect spec (steps, actions and their kinds, transitions, reserved outcomes like \`user_not_found\`). Editors validate against it.
- \`.zitadel/meta/user-schema.json\` (with its companions \`user-property.json\`, \`auth-methods.json\`, \`auth-method.json\`, \`sso-auth-method.json\`) specifies the user-schema dialect (\`x-auth-methods\`, \`x-unique\`, property constraints).
- \`.zitadel/meta/idp-connection.json\` specifies a provider connection file under \`.zitadel/idps/\` (protocol block, credentials as \`\${{ NAME }}\` variable references, claim mapping). A user schema lists the connection slugs it allows under \`x-auth-methods.sso.providers\`.
- The files in \`.zitadel/meta/\` are generated by the CLI; do not edit them. After upgrading the CLI, run the new version's \`doctor --fix\` (\`npx @zitadel/cli@<version> doctor --fix\`) to write its schemas.
- Worked flow examples: https://github.com/zitadel/nextgen/tree/main/apps/api/api/openapi/endpoints/flow_definitions/examples

Never edit \`.zitadel/state.json\` (the scaffold state) or \`.zitadel/secret\` (credentials, git-ignored). Keep \`.zitadel/local/\` out of source control.`;
}

/** The human-facing summary appended to the app `README.md`. */
export function readmeGuidanceSection(ctx: PatchContext): string {
  const deployDryRun = Spelling.at(ctx.cliVersion).command("deploy --dry-run");
  const deploy = Spelling.at(ctx.cliVersion).command("deploy");
  const movePort = movePortCommand(ctx);
  return `## Authentication (Zitadel)

Login for this app is managed by [Zitadel](https://zitadel.com). Try it: start the dev server, open ${ctx.issuer}/register (use this exact origin — passkeys are bound to it), register a user, sign out, and sign in again at /login.

If the dev server's port is taken (\`EADDRINUSE\`), or you want another one, move the app with \`${movePort}\`: it updates the dev script, \`ZITADEL_ISSUER\` and the project's allowed origin together.

The dev server keeps its terminal busy, so run the commands below from a second terminal in this directory.

To change what the login collects or how sign-in works, edit the files under \`.zitadel/schemas/\` and \`.zitadel/flows/\` (each folder has a README), then:

\`\`\`sh
${deployDryRun}
${deploy}
\`\`\``;
}

/** The command that moves the app to another dev port, `<port>` left to fill in. */
function movePortCommand(ctx: PatchContext): string {
  return Spelling.at(ctx.cliVersion).command("setup --dev-port '<port>'");
}

/** What every session hook reads, and that it takes no arguments. */
const HOOK_READS = `It takes no arguments: it reads the project and proxy path that \`configureZitadel()\` set up in the browser page, then makes a no-store read of the same-origin \`${PROXY_PATH}/api/v1/sessions/me?project_id=…\` that the session card itself uses, shared by every component on the page.`;

/** Where the hook does not work, and what a route guard uses instead. */
const HOOK_GUARDS =
  "A route guard or loader is not a component: there, await `sessionStore().settled()` in the browser.";

/** The hook's states, the unconfigured one included. */
const HOOK_STATUS =
  "Its `status` is `loading`, `authenticated`, `unauthenticated` or `error`; `error` is unknown, never signed-out. Until `configureZitadel()` has run, the hook reports `error` with `error.code` `session.no_project`, and it reads again by itself the moment `configureZitadel()` runs.";

/** When the hook reads again, and the one case where the app must ask it to. */
const HOOK_FRESHNESS =
  "Sign-in and sign-out navigate (`post-sign-in-url` / `post-sign-out-url`), so chrome re-reads on the next page load. The hook also reads again by itself after a sign-out widget's `zitadel-signout` event, so a sign-out needs no wiring. After an in-page sign-in that does not navigate, where your app exchanges the handoff itself, call the hook's `refresh()` once that exchange is done.";

/**
 * The guidance sentence for a scaffold whose root component configures the
 * SDK, which every page loads.
 *
 * @param where - Which scaffolded file makes the call, and how.
 * @returns The sentence, saying the hook works anywhere under that component.
 */
function scaffoldConfigures(where: string): string {
  return `The scaffolded ${where}, and every page loads it, so the hook works in any component it renders.`;
}

/**
 * The guidance sentence for a scaffold that does not configure the SDK on
 * every page, naming the call to add and where it goes.
 *
 * @param scaffoldCalls - Where the scaffold calls `configureZitadel()` today.
 * @param projectId - The expression that reads the public project id.
 * @param pkg - The SDK entry that exports `configureZitadel`.
 * @param moduleKind - What kind of module the call goes in.
 * @returns The sentence telling the app to configure the SDK on every page.
 */
function configureOnEveryPage(
  scaffoldCalls: string,
  projectId: string,
  pkg: string,
  moduleKind = "module",
): string {
  const example = moduleKind === "client module" ? "the client component" : "the component";
  return `The scaffold calls \`configureZitadel()\` ${scaffoldCalls}, so a header on a page that does not call it would stay at \`session.no_project\`: call \`configureZitadel({ projectId: ${projectId}, proxyPath: "${PROXY_PATH}" })\` from \`${pkg}\` at module scope of a ${moduleKind} that every page loads (for example ${example} that renders the header), before the hook is used.`;
}

/** Full-file header used when `AGENTS.md` does not exist yet. */
export const AGENTS_HEADER = `# AGENTS.md

Guidance for AI agents working in this repository.

`;

/** Full-file header used when `README.md` does not exist yet. */
export const README_HEADER = "";
