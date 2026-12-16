/**
 * What the hosted cloud's functions answer the console's add-on
 * (`apps/cloud-console`), imported as `@zitadel/cloud-functions/contract`
 * (root ADR 084). Both deploy from `main` together, so a change to a shape
 * changes both sides in one commit. Fields are `snake_case`, as on Zitadel's
 * own wire.
 *
 * Every path is beneath `/cloud/api/` on the cloud's origin, so the
 * console's session cookie reaches it and no CORS is involved. The sign-in
 * widget's calls are beneath `SIGN_IN_PREFIX` instead.
 */

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

/**
 * Where the add-on points the sign-in widget (`signInApiBase`): the functions
 * forward its calls to the server after BotID's check (root ADR 084 §5).
 */
export const SIGN_IN_PREFIX = "/cloud/zitadel";

/**
 * Where the server answers the flow operations: the platform's own, which the
 * console's sign-in widget calls, and each project's (root ADR 101; `*` is a
 * project's id). The paths with no project in them (`/flows`, `/flow`) are
 * gone. A write on a project's path is checked too, so no flow write reaches
 * the server through the functions unchecked.
 */
export const FLOW_COLLECTIONS = ["/platform/flows", "/projects/*/flows"] as const;

/**
 * The widget's two calls that start or advance a sign-in or sign-up, on each
 * of `FLOW_COLLECTIONS`, at the base its API client builds from
 * `SIGN_IN_PREFIX`; `*` is one path segment: a project's or a flow's id.
 * BotID's client marks exactly these, so a write it misses reaches the
 * functions' check unmarked and is refused.
 */
export const FLOW_WRITES: readonly { method: "POST"; path: string }[] = FLOW_COLLECTIONS.flatMap(
  (collection) => [
    { method: "POST" as const, path: `${apiBaseUrl(SIGN_IN_PREFIX)}${collection}` },
    { method: "POST" as const, path: `${apiBaseUrl(SIGN_IN_PREFIX)}${collection}/*/submit` },
  ],
);

/**
 * `POST /cloud/api/account/ensure`'s body: where the page that sent it says
 * the person came from. Onboarding writes it on the person's contact the
 * first time it makes or takes over that contact, and never again (root ADR
 * 084 §3).
 */
export interface EnsureAccountRequest {
  attribution?: SignupAttribution;
}

/**
 * A sign-up's source, as the address of the page that sent it carries it:
 * never stored on the device, so it holds only what the link said.
 */
export interface SignupAttribution {
  /** `cli` when the account was made on the CLI's claim page, `console` otherwise. */
  via: "cli" | "console";
  /** The link's campaign parameters, each up to 100 characters and never an email. */
  utm_source?: string;
  utm_medium?: string;
  utm_campaign?: string;
}

/**
 * A campaign parameter as both sides keep it: trimmed, at most 100
 * characters, with no control character and no `@`, since some mail tools put
 * the reader's address into a link. Anything else is `undefined`, so a bad
 * value is dropped rather than refused.
 */
export function campaignValue(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  const trimmed = value.trim();
  if (!trimmed || trimmed.length > 100 || trimmed.includes("@")) return undefined;
  return /\p{Cc}/u.test(trimmed) ? undefined : trimmed;
}

/** `POST /cloud/api/account/ensure`: starts the person's provisioning, once. */
export interface EnsureAccountResponse {
  /** `started` the first time, `known` once the workflow has run or is running. */
  state: "started" | "known";
}

/** `GET` and `PUT /cloud/api/account/preferences`: the person's email subscriptions. */
export interface EmailPreferences {
  /**
   * Product news and tips: marketing, which onboarding subscribes everyone to
   * and the person may turn off (root ADR 084 §7).
   */
  product_news: boolean;
}

/** `GET /cloud/api/billing`: each team the caller administers, with its billing. */
export interface BillingOverview {
  teams: TeamBilling[];
}

export interface TeamBilling {
  team_id: string;
  team_name: string;
  plan: Plan;
  /** The current billing period, RFC 3339. */
  period: { start: string; end: string };
  usage: UsageLine[];
  /** Unset until a payment method is added through Stripe. */
  payment_method?: { brand: string; last4: string };
  invoices: Invoice[];
}

export interface Plan {
  id: "free" | "pro" | "enterprise";
  name: string;
  /** Minor units of `currency` per month, before usage. */
  base_amount: number;
  currency: string;
}

export interface UsageLine {
  /** The Stripe meter's event name: `monthly_active_users`. */
  metric: string;
  label: string;
  used: number;
  /** What the plan includes before usage is charged; unset for none. */
  included?: number;
}

export interface Invoice {
  id: string;
  number: string;
  /** RFC 3339. */
  issued_at: string;
  /** Minor units. */
  amount: number;
  currency: string;
  status: "draft" | "open" | "paid" | "uncollectible" | "void";
  /** Stripe's hosted invoice page. */
  url: string;
}

/** `POST /cloud/api/billing/portal` and `/checkout`: where Stripe takes over. */
export interface BillingSessionRequest {
  team_id: string;
  /** Checkout only: the plan to subscribe to. */
  plan_id?: Plan["id"];
}

export interface BillingSessionResponse {
  url: string;
}

/** `GET /cloud/api/support/tickets`: the caller's requests, newest first. */
export interface TicketList {
  tickets: Ticket[];
}

export interface Ticket {
  id: string;
  subject: string;
  status: "new" | "waiting_on_us" | "waiting_on_you" | "closed";
  /** RFC 3339. */
  updated_at: string;
}

/** `POST /cloud/api/support/tickets`. */
export interface NewTicket {
  subject: string;
  body: string;
  severity: "question" | "problem" | "outage";
  /** The project it concerns, if any. */
  project_id?: string;
}

/** Every error answer: the shape of Zitadel's own envelope, reduced. */
export interface ErrorBody {
  error: { code: string; message: string };
}
