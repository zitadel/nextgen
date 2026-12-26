import { setTimeout as delay } from "node:timers/promises";

import type { BrowserContext, ElementHandle, JSHandle, Page, Request } from "@playwright/test";

import type { VirtualCredential } from "../authenticator";
import { readPage, type PageView } from "./page";

/** How long one click or keystroke may take. */
const ACT_TIMEOUT_MS = 5_000;
/** How long a page may take to come to rest, however busy it looks. */
const REST_TIMEOUT_MS = 45_000;
/** How long a request may hold a page up; one that takes longer is a stream or a long poll. */
const REQUEST_TIMEOUT_MS = 20_000;
/** How long a page has to hold still to count as at rest: once it has moved, … */
const MOVED_MS = 300;
/** … while it still looks as it did before somebody pressed something, … */
const UNMOVED_MS = 1_500;
/** … and while it says it is busy, which some pages never take back. */
const BUSY_MS = 5_000;
/** How long a page that leads nowhere gets to draw something that does. */
const LATE_MS = 3_000;
/** How long a button may take to wake up once everything is filled in. */
const WAKE_TIMEOUT_MS = 20_000;

type Reading = ReturnType<typeof readPage>;

/** Requests a page may leave open for as long as it lives. */
const OPEN_ENDED = new Set(["eventsource", "websocket", "ping", "media"]);

/** One tab of the browser, and what goes on in it. */
export class Tab {
  /**
   * What the app's server answered 500 or worse, or that it had enough
   * requests (429), since the last time somebody did something.
   */
  crash: { status: number; path: string; page: boolean } | undefined;
  /** What the page's own code threw. */
  error: string | undefined;
  /** What it said in a dialog. */
  readonly dialogs: string[] = [];

  private readonly page: Page;
  private readonly origin: string;
  private readonly pending = new Map<Request, number>();
  private reading: JSHandle<Reading> | undefined;

  private constructor(page: Page, origin: string) {
    this.page = page;
    this.origin = origin;
  }

  static async open(context: BrowserContext, origin: string): Promise<Tab> {
    const page = await context.newPage();
    page.setDefaultTimeout(ACT_TIMEOUT_MS);
    page.setDefaultNavigationTimeout(REST_TIMEOUT_MS);
    const tab = new Tab(page, origin);
    page.on("request", (request) => {
      if (!OPEN_ENDED.has(request.resourceType())) {
        tab.pending.set(request, Date.now());
      }
    });
    page.on("requestfinished", (request) => tab.pending.delete(request));
    page.on("requestfailed", (request) => tab.pending.delete(request));
    page.on("response", (response) => {
      const { origin: from, pathname: path } = new URL(response.url());
      const status = response.status();
      if ((status >= 500 || status === 429) && from === origin) {
        tab.crash = { status, path, page: response.request().isNavigationRequest() };
      }
    });
    page.on("pageerror", (error) => {
      tab.error ??= error.message.split("\n")[0];
    });
    page.on("dialog", (dialog) => {
      tab.dialogs.push(dialog.message());
      dialog.accept().catch(() => undefined);
    });
    return tab;
  }

  async close(): Promise<void> {
    await this.page.close();
  }

  /** Open a path of the app, and wait until its page is at rest. */
  async open(path: string): Promise<PageView> {
    this.forget();
    await this.page.goto(this.origin + path, { waitUntil: "domcontentloaded" });
    return this.rest();
  }

  /** Drop what happened so far: whatever is there afterwards comes from what happens next. */
  forget(): void {
    this.crash = undefined;
    this.error = undefined;
    this.dialogs.length = 0;
  }

  /**
   * Wait until the page holds still, and read it. A page that still looks like
   * `before` gets longer to do something than one that has moved.
   */
  async rest(before?: PageView): Promise<PageView> {
    const old = before && print(before);
    const deadline = Date.now() + REST_TIMEOUT_MS;
    let last = "";
    let since = Date.now();
    for (;;) {
      // A page on its way to the next one cannot be read.
      const view = await this.read().catch(() => undefined);
      const now = Date.now();
      const drawn = view ? print(view) : "";
      if (drawn !== last) {
        last = drawn;
        since = now;
      }
      if (view && now - since >= this.patience(view, drawn === old)) {
        return view;
      }
      if (now > deadline) {
        if (view) {
          return view;
        }
        throw new Error(`${this.page.url()} did not finish loading`);
      }
      await delay(50, undefined, { ref: false });
    }
  }

  private patience(view: PageView, unmoved: boolean): number {
    const now = Date.now();
    if ([...this.pending.values()].some((since) => now - since < REQUEST_TIMEOUT_MS)) {
      return Number.POSITIVE_INFINITY;
    }
    return Math.max(unmoved ? UNMOVED_MS : MOVED_MS, view.busy ? BUSY_MS : 0);
  }

  /** Wait for a page at rest to change by itself. Returns what it became, or nothing. */
  async changed(): Promise<PageView | undefined> {
    const now = print(await this.read());
    const deadline = Date.now() + LATE_MS;
    while (Date.now() < deadline) {
      await delay(100, undefined, { ref: false });
      const view = await this.read().catch(() => undefined);
      if (!view || print(view) !== now) {
        return this.rest();
      }
    }
    return undefined;
  }

  /**
   * Wait until the button called `name` can be pressed, as one cannot while
   * the page checks what was typed or solves a challenge. Returns the page
   * then, or nothing when the button stays as it is.
   */
  async wake(name: string): Promise<PageView | undefined> {
    const deadline = Date.now() + WAKE_TIMEOUT_MS;
    while (Date.now() < deadline) {
      const view = await this.read().catch(() => undefined);
      if (view?.buttons.some(({ text, disabled }) => text === name && !disabled)) {
        return view;
      }
      await delay(100, undefined, { ref: false });
    }
    return undefined;
  }

  /** Read the page as it is right now. */
  async read(): Promise<PageView> {
    const reading = await this.page.evaluateHandle(readPage);
    const view = await reading.evaluate(({ view: seen }) => seen);
    await this.reading?.dispose().catch(() => undefined);
    this.reading = reading;
    return view;
  }

  /** An element of the page as it was last read, by its place in it. */
  async element(at: number): Promise<ElementHandle<Element>> {
    const handle = await this.reading?.evaluateHandle(({ elements }, index) => elements[index], at);
    const element = handle?.asElement();
    if (!element) {
      throw new Error("the page changed while it was being filled in");
    }
    return element as ElementHandle<Element>;
  }

  /** Give this tab a fingerprint reader that holds `credentials`. */
  async authenticator(credentials: readonly VirtualCredential[]): Promise<Authenticator> {
    const cdp = await this.page.context().newCDPSession(this.page);
    await cdp.send("WebAuthn.enable");
    const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
        // A synced passkey, as the software one says it is: a server refuses
        // one that changes its mind about that.
        defaultBackupEligibility: true,
        defaultBackupState: true,
      },
    });
    for (const credential of credentials) {
      await cdp.send("WebAuthn.addCredential", {
        authenticatorId,
        credential: { ...credential, backupEligibility: true, backupState: true },
      });
    }
    return {
      held: async () =>
        (await cdp.send("WebAuthn.getCredentials", { authenticatorId })).credentials,
    };
  }
}

/** The fingerprint reader of a tab. */
export interface Authenticator {
  /** The passkeys in it by now. */
  held(): Promise<VirtualCredential[]>;
}

/** What makes two looks at a page the same look. */
function print({ path, lines, fields, buttons }: PageView): string {
  return JSON.stringify([
    path,
    lines,
    fields.map(({ name, id, type, invalid }) => [name, id, type, invalid]),
    buttons.map(({ text, disabled }) => [text, disabled]),
  ]);
}
