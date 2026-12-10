/**
 * Shop (apps/demo-shop), run on the host for the journeys where the story's
 * product acts rather than the coding agent: its scripted support agent
 * refunds, and the harness signs a user in through its pages, in a real
 * browser, to give the support agent someone to act for.
 */
import { type ChildProcess, spawn } from "node:child_process";
import { openSync } from "node:fs";
import { join } from "node:path";

import { type Browser, chromium, type Page } from "playwright";

import { packageRoot } from "../../src/paths.ts";
import { settings } from "./settings.ts";

export interface ShopEnv {
  readonly url: string;
  readonly zitadelUrl: string;
  readonly projectId: string;
  /** The sdk-next proxy sends it with the sign-in widget's session exchange. */
  readonly projectSecret: string;
  readonly clients: Readonly<
    Record<"web" | "supportAgent" | "api", { id: string; secret: string }>
  >;
}

export interface RunningShop {
  readonly url: string;
  readonly page: Page;
  stop(): Promise<void>;
}

const START_TIMEOUT_MS = 3 * 60 * 1000;

const sleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

async function waitFor(url: string, child: ChildProcess): Promise<void> {
  const deadline = Date.now() + START_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`Shop exited with ${child.exitCode} before it answered (see shop.log)`);
    }
    try {
      await fetch(url, { signal: AbortSignal.timeout(3_000) });
      return;
    } catch {
      await sleep(1_000);
    }
  }
  throw new Error(`Shop did not answer at ${url} within ${START_TIMEOUT_MS / 1000}s`);
}

/** Start `next dev` for Shop with the project's clients, and a browser to use it with. */
export async function startShop(env: ShopEnv, results: string): Promise<RunningShop> {
  const log = openSync(join(results, "shop.log"), "a");
  const port = new URL(env.url).port || "3003";
  const child = spawn("pnpm", ["exec", "next", "dev", "--port", port], {
    cwd: join(packageRoot, "../demo-shop"),
    stdio: ["ignore", log, log],
    detached: true,
    env: {
      ...process.env,
      SHOP_URL: env.url,
      ZITADEL_URL: env.zitadelUrl,
      NEXT_PUBLIC_ZITADEL_PROJECT_ID: env.projectId,
      ZITADEL_PROJECT_SECRET: env.projectSecret,
      // The client the SDK vouches with (on-ramp §2): Shop's web client.
      ZITADEL_CLIENT_ID: env.clients.web.id,
      ZITADEL_CLIENT_SECRET: env.clients.web.secret,
      SHOP_WEB_CLIENT_ID: env.clients.web.id,
      SHOP_WEB_CLIENT_SECRET: env.clients.web.secret,
      SHOP_SUPPORT_AGENT_CLIENT_ID: env.clients.supportAgent.id,
      SHOP_SUPPORT_AGENT_CLIENT_SECRET: env.clients.supportAgent.secret,
      SHOP_API_CLIENT_ID: env.clients.api.id,
      SHOP_API_CLIENT_SECRET: env.clients.api.secret,
    },
  });
  const kill = (): void => {
    try {
      process.kill(-(child.pid as number), "SIGTERM");
    } catch {
      child.kill("SIGTERM");
    }
  };
  let browser: Browser | undefined;
  try {
    await waitFor(env.url, child);
    browser = await chromium.launch(
      settings.chromiumPath ? { executablePath: settings.chromiumPath } : {},
    );
    const page = await browser.newPage();
    const opened = browser;
    return {
      url: env.url,
      page,
      async stop() {
        await opened.close().catch(() => undefined);
        kill();
      },
    };
  } catch (error) {
    await browser?.close().catch(() => undefined);
    kill();
    throw error;
  }
}

/**
 * Sign a new user up through Shop's sign-in: `/signin` starts the code flow,
 * the issuer sends the browser to Shop's `/login`, where the sdk-next widget
 * registers the user, and `/callback` lands on `/orders`. The widget's
 * fields are found by their labels, as a person finds them. When sign-up
 * verifies the email, `codeOf` reads the mailed code.
 */
export async function signUp(
  shop: RunningShop,
  email: string,
  password: string,
  codeOf: () => Promise<string | undefined> = async () => undefined,
): Promise<void> {
  const { page } = shop;
  await page.goto(`${shop.url}/signin`);
  await page.waitForURL(/\/login\?/);
  // The widget renders after the page loads: wait for its first field before looking for the sign-up link.
  await page
    .getByLabel(/e-?mail/i)
    .first()
    .waitFor({ timeout: 30_000 });
  const signUpLink = page
    .getByRole("link", { name: /sign up|register|create/i })
    .or(page.getByRole("button", { name: /sign up|register|create/i }));
  if (
    await signUpLink
      .first()
      .isVisible()
      .catch(() => false)
  ) {
    await signUpLink.first().click();
  }
  const fill = async (label: RegExp, value: string) => {
    const field = page.getByLabel(label).first();
    if (await field.isVisible().catch(() => false)) {
      await field.fill(value);
    }
  };
  await fill(/e-?mail/i, email);
  await fill(/first name|given name/i, "Story");
  await fill(/last name|family name/i, "User");
  await page
    .getByRole("button", { name: /continue|next|sign up|register|create/i })
    .first()
    .click();
  // The password step renders once the first one is sent.
  // Only the inputs: the eye button that shows the password is labelled "password" too.
  const passwords = page.locator("input").and(page.getByLabel(/password/i));
  await passwords.first().waitFor({ timeout: 30_000 });
  for (const field of await passwords.all()) {
    await field.fill(password);
  }
  await page
    .getByRole("button", { name: /continue|next|sign up|register|create|submit/i })
    .first()
    .click();
  // A project whose sign-up verifies the email asks for the mailed code next.
  const box = page.getByTestId("zitadel-code-code");
  const landed = page.waitForURL(/\/orders/, { timeout: 60_000 }).then(() => "orders" as const);
  const asked = box.waitFor({ timeout: 60_000 }).then(
    () => "code" as const,
    () => "none" as const,
  );
  if ((await Promise.race([landed, asked]).catch(() => "orders" as const)) === "code") {
    const code = await codeOf();
    if (code === undefined) {
      throw new Error(`sign-up asked ${email} for an email code, and none arrived`);
    }
    await box.fill(code);
    await box.press("Enter");
  }
  await landed;
}

/** Who Shop's orders page says is signed in, and how: `shop` (its own password) or `zitadel`. */
export interface SignedIn {
  readonly shopper: string;
  readonly via: string;
}

async function signedIn(page: Page): Promise<SignedIn> {
  const orders = page.getByTestId("orders");
  await orders.waitFor({ timeout: 30_000 });
  return {
    shopper: (await orders.getAttribute("data-shopper")) ?? "",
    via: (await orders.getAttribute("data-via")) ?? "",
  };
}

/** Sign in with Shop's own password form, as Shop's users did before Zitadel. */
export async function signInToShop(
  shop: RunningShop,
  email: string,
  password: string,
): Promise<SignedIn> {
  const { page } = shop;
  await page.goto(`${shop.url}/`);
  await page.getByLabel(/^email$/i).fill(email);
  await page.getByLabel(/^password$/i).fill(password);
  await page.getByTestId("shop-sign-in").click();
  await page.waitForURL(/\/orders/, { timeout: 30_000 });
  return signedIn(page);
}

/**
 * Sign in through Zitadel with a password: Shop's `/signin` starts the code
 * flow, the widget on `/login` asks for the email, then the password.
 * `undefined` when it did not land on `/orders` (a wrong password, say).
 */
export async function signInThroughZitadel(
  shop: RunningShop,
  email: string,
  password: string,
): Promise<SignedIn | undefined> {
  const { page } = shop;
  await page.context().clearCookies();
  await page.goto(`${shop.url}/signin`);
  await page.waitForURL(/\/login\?/);
  await page
    .getByLabel(/e-?mail|username|login name/i)
    .first()
    .fill(email);
  await page
    .getByRole("button", { name: /continue|next|sign in/i })
    .first()
    .click();
  await page
    .getByLabel(/password/i)
    .first()
    .fill(password);
  await page
    .getByRole("button", { name: /continue|next|sign in|submit/i })
    .first()
    .click();
  const landed = await page
    .waitForURL(/\/orders/, { timeout: 30_000 })
    .then(() => true)
    .catch(() => false);
  return landed ? signedIn(page) : undefined;
}

/**
 * A user who forgot their password resets it in the browser: "Forgot
 * password?" on Shop's sign-in page, their email, the mailed code in the code
 * box, a new password. `codeOf` reads the code from wherever the mail went.
 * Answers `done` when the reset finished (the widget then leaves `/forgot`),
 * else where it stopped.
 */
export async function resetThroughZitadel(
  shop: RunningShop,
  email: string,
  newPassword: string,
  codeOf: () => Promise<string | undefined>,
): Promise<string> {
  const { page } = shop;
  await page.context().clearCookies();
  await page.goto(`${shop.url}/signin`);
  await page.waitForURL(/\/login\?/);
  await page.getByTestId("forgot-password").click();
  await page.waitForURL(/\/forgot/);
  await page
    .getByLabel(/e-?mail/i)
    .first()
    .fill(email);
  await page
    .getByRole("button", { name: /send|continue|next|reset|submit/i })
    .first()
    .click();
  const box = page.getByTestId("zitadel-code-code");
  if (
    !(await box.waitFor({ timeout: 15_000 }).then(
      () => true,
      () => false,
    ))
  ) {
    return `no code step: ${await alertText(page)}`;
  }
  const code = await codeOf();
  if (code === undefined) {
    return "no mail";
  }
  await box.fill(code);
  // The code goes back with the action that sent it, which the code box names.
  const action = await page.getByTestId("zitadel-code").getAttribute("action");
  await page.getByTestId(`zitadel-action-${action}`).click();
  const password = page.getByLabel(/password/i).first();
  if (
    !(await password.waitFor({ timeout: 15_000 }).then(
      () => true,
      () => false,
    ))
  ) {
    return `no password step: ${await alertText(page)}`;
  }
  await password.fill(newPassword);
  await page
    .getByRole("button", { name: /continue|next|save|set|submit|reset/i })
    .first()
    .click();
  const left = await page
    .waitForURL((url) => !url.pathname.startsWith("/forgot"), { timeout: 30_000 })
    .then(
      () => true,
      () => false,
    );
  return left ? "done" : `stayed: ${await alertText(page)}`;
}

/** The text of the widget's error banner, if it shows one. */
async function alertText(page: Page): Promise<string> {
  const alert = page.getByRole("alert").first();
  return (await alert.isVisible()) ? ((await alert.textContent()) ?? "").trim() : "no error shown";
}

/** Press "Ask support for a refund" on the user's nth order (from 1) and read what the support agent answered. */
export async function askSupport(
  shop: RunningShop,
  position: number,
): Promise<{ status: string; text: string }> {
  const { page } = shop;
  await page.goto(`${shop.url}/orders`);
  // Order ids are unique per user (`ord_8812_2`); the story knows its orders by their place on the page.
  const button = page.locator('[data-testid^="refund-ord_"]').nth(position - 1);
  const orderId = ((await button.getAttribute("data-testid")) ?? "").slice("refund-".length);
  await button.click();
  const note = page.getByTestId(`note-${orderId}`);
  await note.waitFor({ timeout: 60_000 });
  return {
    status: (await note.getAttribute("data-note")) ?? "",
    text: (await note.textContent()) ?? "",
  };
}
