import { test as base, type Page } from "@playwright/test";

import { waitForHandshake } from "./handshake";
import { connectZitadel } from "./index";
import { enableVirtualPasskey, type VirtualPasskey } from "./passkey";
import { browserSessionCookieName, secureSessionCookie, sessionCookieName } from "./session";
import type {
  ConnectedZitadel,
  Identity,
  MintedSession,
  SeededUser,
  SeedSessionInput,
  SeedUserInput,
  SeedUsersTemplate,
} from "./types";

export interface AuthenticatedPage {
  /** A page in its own context, already carrying the session cookie. */
  page: Page;
  user: SeededUser;
  session: MintedSession;
}

export interface ZitadelTestFixtures {
  /** Per-test seeding; each call mints unique data on the shared instance. */
  seed: {
    user(input?: SeedUserInput): Promise<SeededUser>;
    users(count: number, template?: SeedUsersTemplate): Promise<SeededUser[]>;
    /** Unused email+password for registration flows — creates nothing. */
    identity(): Identity;
    /** Seeded user + headless real-flow login; password flows only. */
    session(input?: SeedSessionInput): Promise<MintedSession>;
  };
  /**
   * Start the test authenticated: a fresh user, a real session minted through
   * the flow API, and its cookie injected into a dedicated browser context,
   * under the server's name ({@link browserSessionCookieName}) and under the
   * project's ({@link sessionCookieName}) for its `baseURL`, so it signs the
   * app in whichever cookie its proxy reads. The default `page`
   * stays signed out for login-flow tests. Requires `use.baseURL` (every withZitadel
   * consumer sets it).
   */
  authenticatedPage: AuthenticatedPage;
  /**
   * Virtual passkey authenticator attached to the default `page`, disposed on
   * teardown. On-demand: tests that don't request it pay nothing. Chromium
   * only — see `enableVirtualPasskey` for the constraints.
   */
  passkey: VirtualPasskey;
}

export interface ZitadelWorkerFixtures {
  /** Connection to the suite's instance, resolved once per worker. */
  zitadel: ConnectedZitadel;
}

export const test = base.extend<ZitadelTestFixtures, ZitadelWorkerFixtures>({
  zitadel: [
    // Playwright derives fixture dependencies from the destructuring pattern,
    // so the empty pattern is required here.
    // biome-ignore lint/correctness/noEmptyPattern: Playwright fixture signature requires the destructuring pattern
    async ({}, use) => {
      const handshakePath = process.env.ZITADEL_TESTING_HANDSHAKE;
      if (!handshakePath) {
        throw new Error(
          "ZITADEL_TESTING_HANDSHAKE is not set. Point it at the handshake file " +
            "written by the script that boots the instance (see @zitadel/testing docs).",
        );
      }
      // Wait, don't read-once: the supervisor's Playwright readiness URL is
      // the instance's /readyz, which answers as soon as the *server* and its
      // database are up — the handshake lands only after *bootstrap*
      // (project, schema, flows) completes a moment later. Suites with an
      // `app` entry never see the gap (the app runner waits for the handshake
      // before the app reports ready), but in app-less mode the first worker
      // can get here first. Bootstrap after readiness is seconds at most, so
      // the default wait is generous; a bootstrap failure surfaces as this
      // timeout.
      await use(connectZitadel(await waitForHandshake(handshakePath)));
    },
    // `auto`: every worker waits for the bootstrapped instance before its
    // first test, including tests that use no fixture. Without it, a
    // `page`-only test in an app-less suite can navigate during the
    // bootstrap window and observe a project-less deployment — truthful,
    // rendered as the setup hint, and not what any suite means to test.
    // For app-ful suites this is a one-time handshake file read per worker.
    { scope: "worker", auto: true },
  ],
  seed: async ({ zitadel, baseURL }, use) => {
    await use({
      user: (input) => zitadel.seedUser(input),
      users: (count, template) => zitadel.seedUsers(count, template),
      identity: () => zitadel.identity(),
      // The suite's baseURL is the app origin the project allowlists.
      session: (input) => zitadel.seedSession({ origin: baseURL, ...input }),
    });
  },
  passkey: async ({ page }, use) => {
    const passkey = await enableVirtualPasskey(page);
    await use(passkey);
    await passkey.dispose();
  },
  authenticatedPage: async ({ browser, zitadel, baseURL }, use) => {
    if (!baseURL) {
      throw new Error(
        "authenticatedPage requires `use.baseURL` so the session cookie can be " +
          "scoped to the app under test.",
      );
    }
    const session = await zitadel.seedSession({ origin: baseURL });
    const context = await browser.newContext({ baseURL });
    // `addCookies` takes either url or domain/path; url derives the rest. The
    // session goes in under both names, so it signs the app in whichever its
    // proxy reads: a server SDK and the dev proxy setup writes read the
    // project's cookie (ADR 073), a proxy that passes the server's cookie
    // through reads that one. Both are the names a browser at baseURL holds,
    // with Secure and the `__Host-` prefix unless it is loopback http (ADR 083).
    const { path: _path, ...cookie } = session.cookie;
    const secure = secureSessionCookie(baseURL);
    await context.addCookies([
      { ...cookie, name: browserSessionCookieName(baseURL), secure, url: baseURL },
      {
        ...cookie,
        name: sessionCookieName(zitadel.handle.projectId, baseURL),
        secure,
        url: baseURL,
      },
    ]);
    const page = await context.newPage();
    await use({ page, user: session.user, session });
    await context.close();
  },
});

export { expect } from "@playwright/test";
export { applyAppEnvTemplate, nextAppEnv, viteAppEnv } from "./app-env";
export type { AppEnvTemplate } from "./app-env";
export {
  clickFlowAction,
  enterCode,
  fillFlowField,
  flowAction,
  flowField,
  loginWithPassword,
  loginWithPasskey,
  registerWithPassword,
  registerWithPasskey,
} from "./flows";
export type {
  FlowActionOptions,
  FlowFieldOptions,
  LoginCredentials,
  PasswordRegistrationDetails,
  ProfileEntry,
  RegistrationDetails,
} from "./flows";
export { enableVirtualPasskey } from "./passkey";
export type { VirtualPasskey } from "./passkey";
export { withZitadel } from "./playwright-config";
export type { WithZitadelOptions } from "./playwright-config";
export { identity } from "./seed";
export { browserSessionCookieName, SESSION_COOKIE_NAME, sessionCookieName } from "./session";
export type {
  ConnectedZitadel,
  Identity,
  InstanceHandle,
  MintedSession,
  SeededUser,
  SeedSessionInput,
  SeedUserInput,
  SeedUsersTemplate,
} from "./types";
