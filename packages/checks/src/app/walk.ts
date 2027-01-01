import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";
import type { Browser, BrowserContext } from "@playwright/test";

import { chooseAction, describeLack, lacking, leavesPassword } from "../choose";
import { CHECKS_FILE } from "../configuration";
import type { IdpDouble } from "../idp";
import type {
  CheckTarget,
  Credential,
  JourneyIntent,
  JourneyResult,
  Person,
  StuckStep,
  UserFacts,
  Walk,
} from "../login";
import { asksForHeldPassword, isCredentialField } from "../values";
import type { PageView } from "./page";
import { isProvider, readScreen, type PageInput, type PageScreen } from "./screen";
import type { AppServer } from "./server";
import type { AppSettings } from "./settings";
import { Tab, type Authenticator } from "./tab";
import { saysClosed, turnsAway } from "./words";

/** How many pages somebody goes through before they give up. */
const MAX_PAGES = 14;

/** What leads from signing in to signing up, on a page people sign in on. */
const SIGN_UP = /\b(sign ?up|register|join|(create|new|open) (an? |your )?account)\b/i;

/** An app that runs, and what it takes to visit it. */
export interface RunningApp {
  settings: AppSettings;
  server: AppServer;
  browser: Browser;
  target: CheckTarget;
  idp: IdpDouble;
}

/** Walk people through an app's own pages. */
export function walkPages(app: RunningApp): Walk {
  return async (person, intent, facts) => {
    const signsUp = intent.purpose === "register" && !intent.from;
    const start = signsUp ? app.settings.sign_up : app.settings.sign_in;
    if (start === undefined) {
      return new Visit(app, person, intent, facts).closed();
    }
    // English words on the buttons are what the walk goes by.
    const context = await app.browser.newContext({ locale: "en-US" });
    try {
      // A loader that names functions as it compiles them, as tsx does,
      // leaves calls in the page's code to a helper the page does not have.
      await context.addInitScript("globalThis.__name = (value) => value");
      return await new Visit(app, person, intent, facts).walk(context, start);
    } finally {
      if (intent.sso) {
        app.idp.clear(intent.sso.slug);
      }
      await context.close().catch(() => undefined);
    }
  };
}

type Session = Pick<JourneyResult, "userId" | "factors">;
type Stopped = NonNullable<JourneyResult["stopped"]>;

/** Why somebody can get no further on a page, as far as the page shows it. */
interface DeadEnd {
  why: StuckStep["why"];
  failure: string;
  stopped: Stopped;
  /** What the page said. */
  error?: string;
  /** It says nothing about whether people like them may get in. */
  inconclusive?: true;
}

/** One person's way through the app, from the first page to a session or a dead end. */
class Visit {
  private readonly app: RunningApp;
  private readonly person: Person;
  private readonly intent: JourneyIntent;
  private readonly facts: UserFacts;
  private readonly trail: string[] = [];
  private readonly asked = new Map<string, string>();
  private readonly enrolled: Credential[] = [];
  private skippedAt: string | undefined;
  /** How often they went to their provider. */
  private trips = 0;
  /** How much the app had printed when they came, and then when they last pressed something. */
  private printed = 0;
  /** The sessions there were before they came. */
  private earlier: ReadonlySet<string> | undefined;
  /** What they pressed on which page, to notice going round in circles. */
  private readonly been = new Set<string>();
  private readonly detours = new Set<string>();

  constructor(app: RunningApp, person: Person, intent: JourneyIntent, facts: UserFacts) {
    this.app = app;
    this.person = person;
    this.intent = intent;
    this.facts = facts;
  }

  /** The app has no page for what they came for. */
  closed(): JourneyResult {
    return {
      ...this.stopped(
        `sign-up is closed: "app" in ${CHECKS_FILE} names no "sign_up" page`,
        "refused",
      ),
      closed: true,
    };
  }

  /**
   * Walk the app from `start`. Where the app does not let them in, whatever
   * it says and however it broke, Zitadel is asked whether it did.
   */
  async walk(context: BrowserContext, start: string): Promise<JourneyResult> {
    const result = await this.go(context, start);
    if (result.signedIn || !this.earlier) {
      return result;
    }
    try {
      const session = await this.session();
      return session ? { ...result, session: session.factors } : result;
    } catch {
      return { ...result, inconclusive: true };
    }
  }

  private async go(context: BrowserContext, start: string): Promise<JourneyResult> {
    const { origin } = this.app.target;
    try {
      this.earlier = new Set((await this.sessions()).map(({ session_id }) => session_id));
      const tab = await Tab.open(context, origin);
      const passkeys = await tab.authenticator(this.person.authenticator.export());
      this.printed = this.app.server.printed();
      let view = await tab.open(start);
      for (let page = 0; page < MAX_PAGES; page += 1) {
        await this.keep(passkeys);
        const session = await this.session();
        // Whoever dodges the second factor tries the door on every page.
        if (session || (this.intent.skipSecondFactor && page > 0)) {
          // Beside the page they are on, which may still ask for more.
          const beside = await Tab.open(context, origin);
          const known = await this.known(beside);
          await beside.close();
          if (known) {
            return session ? this.in(session) : this.outside(this.read(view));
          }
        }
        const askedAgain = this.app.idp.askedAgain;
        const { trips } = this;
        const before = await this.goOn(tab, view);
        if ("why" in before) {
          // Some pages draw what matters a moment after everything else.
          const late = ["nothing", "provider"].includes(before.why) && (await tab.changed());
          if (late) {
            view = late;
            continue;
          }
          await this.keep(passkeys);
          return await this.end(tab, this.read(view), before);
        }
        view = await tab.rest(before);
        if (this.app.idp.askedAgain > askedAgain || (trips === 1 && this.trips === 2)) {
          // Their provider had to vouch for them once more, and sent them back
          // to a page they have been on.
          this.been.clear();
          continue;
        }
        const dead = isSame(before, view) ? this.unmoved(tab, before, view) : undefined;
        if (dead) {
          await this.keep(passkeys);
          return await this.end(tab, this.read(view), dead);
        }
      }
      return this.stopped(`did not finish within ${MAX_PAGES} pages`, "broken");
    } catch (error) {
      const said = error instanceof Error ? error.message : String(error);
      return this.stopped(said.split("\n")[0] ?? said, "broken");
    }
  }

  /**
   * Do what this person does on a page: fill it in and press what leads on.
   * Returns the page as it was when they pressed it, or why there is nothing
   * to press.
   */
  private async goOn(tab: Tab, view: PageView): Promise<PageView | DeadEnd> {
    const { person, intent } = this;
    const { crash } = tab;
    let screen = this.read(view);
    if (crash?.page) {
      return this.crashed(crash);
    }
    tab.forget();

    const connection = this.facts.connections.find(({ slug }) => slug === intent.sso?.slug);
    const provider =
      connection && view.buttons.find((candidate) => isProvider(candidate, connection));
    const sso = this.trips === 0 ? intent.sso : undefined;
    // A page may send them there once more, to show that it is still them:
    // nobody adds a passkey on an older sign-in at their provider.
    const again = this.trips === 1 && screen.fields.length === 0 && !offersPasskey(screen);
    if (intent.sso && provider && (sso || again)) {
      this.app.idp.enqueue(intent.sso.slug, intent.sso.claims);
      this.trips += 1;
      await this.press(tab, screen, provider.text, provider.at);
      return view;
    }
    // One page for both starts out as the sign-in, and has a way over to sign-up.
    const { sign_in, sign_up } = this.app.settings;
    const both = intent.purpose === "register" && !intent.from && sign_up === sign_in;
    if ((both || intent.from === "link") && this.trail.length === 0) {
      const over = view.buttons.find(({ submits, text }) => !submits && SIGN_UP.test(text));
      if (over) {
        await this.press(tab, screen, over.text, over.at);
        return view;
      }
      if (!both) {
        return {
          why: "nothing",
          failure: `page "${screen.name}" has no link to sign up`,
          stopped: "stuck",
        };
      }
    }
    const asksPasskey = screen.fields.length === 0 && offersPasskey(screen);
    if (sso && (asksPasskey || screen.fields.some(isCredentialField))) {
      return {
        why: "provider",
        failure: `page "${screen.name}" asks for a ${asksPasskey ? "passkey" : "password"}, and no page before it offered ${sso.slug}`,
        stopped: "stuck",
      };
    }

    let filled = view;
    if (await this.fill(tab, screen)) {
      // What was typed may have woken a button up, or drawn another field.
      filled = await tab.read();
      screen = this.read(filled);
    }
    const choice = chooseAction(screen, person.holds(), intent, this.detours);
    if ("stuck" in choice) {
      // A page that says it is broken offers nothing either.
      if (crash) {
        return this.crashed(crash);
      }
      // A page that is empty, missing or still loading offers nothing either,
      // and one they typed something into may be waiting for an email. Only
      // one that lets others in, or says that nobody new gets in, is an answer.
      const tells =
        lacking(screen, person.holds(), intent.purpose).length > 0 ||
        (this.asked.size === 0 && screen.actions.some(({ kind }) => kind === "sso")) ||
        saysClosed(filled.lines.join("\n"));
      const unsaid =
        intent.purpose === "register" ? ", and does not say that sign-up is closed" : "";
      return {
        why: "nothing",
        failure: tells ? choice.stuck : choice.stuck + unsaid,
        stopped: "stuck",
        ...(tells ? {} : { inconclusive: true }),
      };
    }
    const { action } = choice;
    const step = `${screen.name}:${screen.fields.map(({ name }) => name).join()}:${action}`;
    if (this.been.has(step)) {
      return {
        why: "circles",
        failure: `went round in circles: "${action}" on page "${screen.name}" led back to it`,
        stopped: "stuck",
        ...this.unlessSkipped(),
      };
    }
    this.been.add(step);
    if (filled.buttons.some(({ text, disabled }) => text === action && disabled)) {
      const awake = await tab.wake(action);
      if (!awake) {
        return {
          why: "unmoved",
          failure: `"${action}" on page "${screen.name}" cannot be pressed, though everything is filled in`,
          stopped: "stuck",
          ...this.unlessSkipped(),
        };
      }
      filled = awake;
      screen = this.read(filled);
    }
    if (choice.skips) {
      this.skippedAt = screen.name;
    }
    if (choice.detour) {
      this.detours.add(`${screen.name}:${action}`);
    }
    await this.press(tab, screen, action, screen.places.get(action) ?? -1);
    return filled;
  }

  private async press(tab: Tab, screen: PageScreen, name: string, at: number): Promise<void> {
    this.trail.push(`${screen.name} → ${name}`);
    this.printed = this.app.server.printed();
    await (await tab.element(at)).click();
  }

  /** The page is the same as before they pressed something: what it says about it. */
  private unmoved(tab: Tab, before: PageView, after: PageView): DeadEnd {
    const { name } = this.read(after);
    const { purpose, from } = this.intent;
    if (tab.crash) {
      return this.crashed(tab.crash);
    }
    const said = refusalOf(before, after, tab.dialogs);
    return said
      ? {
          why: "refused",
          failure: `stuck at page "${name}": ${said}`,
          stopped: "refused",
          error: said,
          ...(turnsAway(said, purpose === "login" || from === "form")
            ? {}
            : { inconclusive: true }),
        }
      : {
          why: "unmoved",
          failure: `nothing happened on page "${name}"${
            tab.error ? ` (it threw: ${tab.error})` : ""
          }`,
          stopped: "stuck",
          ...this.unlessSkipped(),
        };
  }

  /**
   * A page that does not say why it goes nowhere tells nothing. After a skip
   * link it does: that the link leads nowhere is what keeps them out.
   */
  private unlessSkipped(): Pick<DeadEnd, "inconclusive"> {
    return this.skippedAt === undefined ? { inconclusive: true } : {};
  }

  private read(view: PageView): PageScreen {
    return readScreen(view, this.facts, this.intent, this.person.email);
  }

  /** Fill in what the page asks for and this person can answer; whether there was anything. */
  private async fill(tab: Tab, screen: PageScreen): Promise<boolean> {
    const { person, intent } = this;
    const hadPassword = person.hasPassword();
    const leaves = leavesPassword(screen, person.holds(), intent);
    let filled = false;
    for (const input of screen.inputs) {
      const { asked, from } = input;
      if (
        from.readOnly ||
        (!hadPassword && asksForHeldPassword(asked, intent.purpose)) ||
        (leaves && isCredentialField(asked))
      ) {
        continue;
      }
      // Who they are is theirs to say, whatever a page has filled in for them.
      const own = asked.type === "email" || asked.name === this.facts.identifier;
      if (own) {
        delete asked.value;
      }
      const value = person.valueFor(asked);
      if (String(value) === from.value && from.type !== "radio") {
        continue;
      }
      const empty = from.value === "" || from.type === "radio" || from.type === "checkbox";
      if (empty && !this.asked.has(asked.name)) {
        this.asked.set(asked.name, screen.name);
      }
      await put(tab, input, value);
      filled = true;
    }
    if (!hadPassword && person.hasPassword() && !this.enrolled.includes("password")) {
      this.enrolled.push("password");
    }
    return filled;
  }

  /** Take over the passkeys the browser made. */
  private async keep(passkeys: Authenticator): Promise<void> {
    const held = await passkeys.held();
    if (held.length > this.person.authenticator.export().length) {
      this.enrolled.push("passkey");
    }
    this.person.authenticator.import(held);
  }

  private async sessions() {
    const { baseUrl, projectId, projectSecret, signal } = this.app.target;
    const api = createZitadelApi(new ZitadelClient({ baseUrl, token: projectSecret, signal }));
    const { sessions } = await api.querySessions(projectId, {
      limit: 100,
      sorting: { field: "created_at", direction: "desc" },
    });
    return sessions;
  }

  /** The session Zitadel has for them since they came, whatever the app makes of it. */
  private async session(): Promise<Session | undefined> {
    const found = (await this.sessions()).find(
      ({ session_id, state }) => state === "active" && !this.earlier?.has(session_id),
    );
    return (
      found && {
        userId: found.user_id ?? undefined,
        factors: found.factors.map(({ method, payload }) => ({
          method,
          userVerified: payload?.method === "passkey" ? payload.user_verified : undefined,
        })),
      }
    );
  }

  /** Whether the app itself says who they are. */
  private async known(tab: Tab): Promise<boolean> {
    const { account, sign_in } = this.app.settings;
    const { person, facts } = this;
    const view = await tab.open(account);
    const path = (address: string) => address.split(/[?#]/)[0];
    // A sign-in page may well say who was here last.
    if (view.path === path(sign_in) && path(account) !== path(sign_in)) {
      return false;
    }
    const identifier = facts.identifier && person.values.get(facts.identifier);
    const shown = [...view.lines, ...view.fields.map(({ value }) => value)]
      .join("\n")
      .toLowerCase();
    return [person.email, identifier].some(
      (name) => typeof name === "string" && shown.includes(name.toLowerCase()),
    );
  }

  /**
   * The person can get no further. What the page said is not all there is to
   * it: Zitadel may have signed them in and the app lost it, or the app may
   * let them in without asking Zitadel.
   */
  private async end(tab: Tab, screen: PageScreen, dead: DeadEnd): Promise<JourneyResult> {
    this.trail.push(`${screen.name} ✗`);
    const { account } = this.app.settings;
    const session = await this.session();
    // In the tab they are in, for an app that keeps a session to one tab.
    if (await this.known(tab).catch(() => false)) {
      return session ? this.in(session) : this.outside(screen);
    }
    if (session && dead.stopped === "stuck" && !screen.login && !offersPasskey(screen)) {
      return {
        ...this.stopped(
          `Zitadel signed them in, but "${account}" does not show their email address`,
          "stuck",
        ),
        stuck: this.stuckAt(screen, "lost"),
      };
    }
    const lacks = lacking(screen, this.person.holds(), this.intent.purpose);
    const failure =
      dead.why === "refused" && lacks.length > 0
        ? `${dead.failure} (${describeLack(screen, lacks)})`
        : dead.failure;
    return {
      ...this.stopped(failure, dead.stopped),
      ...(dead.inconclusive ? { inconclusive: true } : {}),
      stuck: this.stuckAt(screen, dead.why, dead.error),
      ...(dead.error ? { refusal: { step: screen.name, error: dead.error } } : {}),
    };
  }

  /** The app shows them as signed in, and it did not get that from Zitadel. */
  private outside(screen: PageScreen): JourneyResult {
    return {
      ...this.stopped(
        `"${this.app.settings.account}" shows them as signed in, but Zitadel has no session for them`,
        "stuck",
      ),
      signedIn: true,
      stuck: this.stuckAt(screen, "outside"),
    };
  }

  private stuckAt(screen: PageScreen, why: StuckStep["why"], error?: string): StuckStep {
    return {
      step: screen.name,
      why,
      fields: screen.fields.map(({ name }) => name),
      offers: screen.actions.map(({ name, kind }) => ({ name, kind })),
      lacks: lacking(screen, this.person.holds(), this.intent.purpose),
      ...(error ? { error } : {}),
    };
  }

  private crashed({ status, path }: NonNullable<Tab["crash"]>): DeadEnd {
    if (status === 429) {
      return {
        why: "refused",
        failure: `the app had enough requests for now and answered 429 on ${path}`,
        stopped: "broken",
      };
    }
    const [first] = this.app.server.output(this.printed).split("\n");
    return {
      why: "crashed",
      failure: `the app answered ${status} on ${path}${
        first ? `, and printed "${first.trim().slice(0, 300)}"` : ""
      }`,
      stopped: "broken",
    };
  }

  private in({ userId, factors }: Session): JourneyResult {
    const { trail, asked, enrolled, skippedAt, intent } = this;
    // Whoever came for their provider and got in another way did not get
    // what the check is about.
    if (intent.sso && this.trips === 0) {
      return {
        ...this.stopped(
          `got in without ${intent.sso.slug}: no page on the way offered it`,
          "stuck",
        ),
        signedIn: true,
      };
    }
    return { ok: true, trail, signedIn: true, userId, factors, asked, enrolled, skippedAt };
  }

  private stopped(failure: string, stopped: Stopped): JourneyResult {
    const { trail, asked, enrolled, skippedAt } = this;
    return {
      ok: false,
      trail,
      failure,
      stopped,
      signedIn: false,
      factors: [],
      asked,
      enrolled,
      skippedAt,
    };
  }
}

async function put(tab: Tab, { from }: PageInput, value: unknown): Promise<void> {
  const element = await tab.element(from.at);
  switch (from.type) {
    case "checkbox":
    case "radio":
      // Drawn ones cover the real one, so the click goes to it all the same.
      await element.dispatchEvent("click");
      return;
    case "select":
      await element.selectOption(String(value));
      return;
    case "datetime-local":
      await element.fill(String(value).slice(0, 16));
      return;
    default:
      await element.fill(String(value));
  }
}

const offersPasskey = (screen: PageScreen): boolean =>
  screen.actions.some(({ kind }) => kind.startsWith("passkey"));

/** Whether it is still the same page asking for the same things. */
function isSame(before: PageView, after: PageView): boolean {
  const form = ({ path, heading, fields, buttons }: PageView) =>
    JSON.stringify([
      path,
      heading,
      fields.map(({ name, id, type }) => [name, id, type]),
      buttons.map(({ text }) => text),
    ]);
  return form(before) === form(after);
}

/** What a page that stayed where it was has to say about it. */
function refusalOf(
  before: PageView,
  after: PageView,
  dialogs: readonly string[],
): string | undefined {
  const fresh = (now: string[], then: string[]) => now.filter((line) => !then.includes(line));
  const said =
    [
      dialogs,
      fresh(after.alerts, before.alerts),
      fresh(after.lines, before.lines),
      // A browser that stops a press leaves the fields as they were. One that
      // draws them again, empty, finds fault with that and tells nobody.
      after.fields
        .filter(({ invalid, value }, at) => invalid && value === before.fields[at]?.value)
        .map((field) => `${field.label || field.name}: ${field.invalid}`),
      after.alerts,
    ].find((lines) => lines.length > 0) ?? [];
  return said.length > 0 ? [...new Set(said)].join(" ").slice(0, 300) : undefined;
}
