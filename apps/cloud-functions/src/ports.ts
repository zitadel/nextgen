import type {
  EmailPreferences,
  NewTicket,
  Plan,
  SignupAttribution,
  TeamBilling,
  Ticket,
} from "./contract";

/**
 * The three systems the functions sit between (root ADR 084 §2), each behind
 * an interface so a route or a workflow names what it needs, never a vendor
 * SDK. `src/zitadel.ts` reads the person and their teams live, and
 * `src/mock.ts` answers the rest in memory; the live adapters replace it
 * system by system, in the order of the ADR's sequence.
 */
export interface Systems {
  zitadel: Directory;
  stripe: Billing;
  hubspot: Crm;
}

/** A person signed in to the platform project, as Zitadel's `GET /sessions/me` names them. */
export interface Caller {
  user_id: string;
  email: string;
  display?: string;
}

/** A Zitadel team: what owns projects, and so what pays for them. */
export interface Team {
  id: string;
  name: string;
  /** The team Zitadel creates on a person's first session, as the server names it. */
  personal: boolean;
  /** When the person joined it (RFC 3339): for the personal team, their first session. */
  joined_at: string;
}

/** Zitadel, read as the person (their session cookie) or as the cloud's operator. */
export interface Directory {
  /** The person behind the session cookie, or `undefined` when it carries none. */
  caller(cookie: string): Promise<Caller | undefined>;
  /**
   * The teams the person is an active admin of (`GET /platform/users/me/teams`):
   * the teams whose billing they may see and change (ADR 099 §1).
   */
  administeredTeams(cookie: string): Promise<Team[]>;
  /** Every team's usage in one hour, as the cloud's operator reads it (§6, §8). */
  usage(hour: UsageWindow): Promise<UsageRecord[]>;
  /** Sets the limits a team's plan allows, which the server enforces (§6, §8). */
  applyPlan(teamId: string, plan: Plan["id"]): Promise<void>;
}

/** One complete hour, RFC 3339 at both ends. */
export interface UsageWindow {
  start: string;
  end: string;
}

/**
 * One team's count of one metric in one hour. For `monthly_active_users` it
 * is the users whose first activity of the month fell into that hour, so the
 * month's sum is its MAU (§6).
 */
export interface UsageRecord {
  team_id: string;
  /** The Stripe meter's event name. */
  metric: string;
  value: number;
  /** The hour's start, RFC 3339: what Stripe dates the event with. */
  at: string;
  /** `team:metric:hour`: Stripe counts a re-sent hour once. */
  identifier: string;
}

/** Stripe: a customer per team, its subscription, invoices and meters. */
export interface Billing {
  /** Whether the team has a customer yet: what tells a provisioned person from a new one. */
  hasCustomer(team: Team): Promise<boolean>;
  /** Finds the team's customer, or creates it, answering the calls it made. */
  ensureCustomer(team: Team, owner: Caller): Promise<BillingWrite & { customer_id: string }>;
  overview(team: Team): Promise<TeamBilling>;
  /** Stripe's Customer Portal, where payment methods and invoices are managed. */
  portalUrl(team: Team, returnUrl: string): Promise<string>;
  /** Stripe Checkout for a subscription to `plan`. */
  checkoutUrl(team: Team, plan: Plan["id"], returnUrl: string): Promise<string>;
  /** Sends meter events; one Stripe already counted is no error. */
  reportUsage(records: UsageRecord[]): Promise<void>;
  /** A webhook's event once its signature checks out, or `undefined`. */
  parseWebhook(body: string, signature: string | null): Promise<BillingEvent | undefined>;
  /** The team a customer is for, and the plan its subscription is on now. */
  planOf(customerId: string): Promise<{ team_id: string; plan: Plan["id"] }>;
}

/**
 * The calls a write made to Stripe, or, until its live adapter lands, would
 * have made (§9). A workflow step returns them, so its run shows them.
 */
export interface BillingWrite {
  requests: BillingRequest[];
}

/** One call to Stripe's HTTP API, on the one account its secret key names. */
export interface BillingRequest {
  /** What the call does, naming our ids and never an email: what a log line may show. */
  label: string;
  method: "GET" | "POST";
  /** Path and query beneath the API's origin. */
  path: string;
  headers?: Record<string, string>;
  /** Form fields, which the live client sends form-encoded, as Stripe takes them. */
  body?: Record<string, string>;
}

/** The webhooks that change what a team may do: its subscription or an invoice. */
export interface BillingEvent {
  /** Stripe's event id, which a redelivery repeats. */
  id: string;
  type: string;
  customer_id: string;
}

/**
 * HubSpot: contacts, leads, email subscriptions and tickets. A person is a
 * contact, and their sign-up a lead on it; HubSpot makes the company itself,
 * from the contact's email domain (§3). A team reaches HubSpot only once it
 * pays (§7).
 */
export interface Crm {
  /**
   * Finds the person's contact by their Zitadel id, else takes over the one
   * HubSpot already has for their email, else creates it. HubSpot's own
   * workflow then sends the onboarding mail (§7). A contact it takes over or
   * creates gets `attribution`, the sign-up's first touch; one it finds by the
   * id keeps what it has (§3).
   */
  upsertContact(
    person: Caller,
    attribution?: SignupAttribution,
  ): Promise<CrmWrite & { contact_id: string }>;
  /**
   * Subscribes the person to the newsletter and the security mail, which they
   * may unsubscribe from, wherever HubSpot holds no choice of theirs yet: an
   * unsubscribe is never undone (§7).
   */
  subscribe(person: Caller): Promise<CrmWrite>;
  /** Finds the lead of the person's sign-up by their Zitadel id, or creates it on their contact. */
  ensureLead(person: Caller, contactId: string): Promise<CrmWrite & { lead_id: string }>;
  emailPreferences(person: Caller): Promise<EmailPreferences>;
  setEmailPreferences(person: Caller, preferences: EmailPreferences): Promise<void>;
  tickets(person: Caller): Promise<Ticket[]>;
  createTicket(person: Caller, ticket: NewTicket): Promise<Ticket>;
}

/**
 * The calls a write made to the CRM, or, until its live adapter lands, would
 * have made (§9). A workflow step returns them, so its run shows them.
 */
export interface CrmWrite {
  requests: CrmRequest[];
}

/** One call to the CRM's HTTP API. */
export interface CrmRequest {
  /** What the call does, naming our ids and never an email: what a log line may show. */
  label: string;
  method: "GET" | "POST" | "PATCH" | "PUT";
  /** Path and query beneath the API's origin. */
  path: string;
  body?: unknown;
}

/** A wake-up: the project has events its webhooks were not sent yet (root ADR 103 §4). */
export interface WebhookWake {
  project_id: string;
}

/** When a wake-up is delivered, and what makes a second one for the same moment the same. */
export interface WakeSchedule {
  delay_seconds: number;
  /** Wake-ups of one project due in the same second share it, and the queue delivers one. */
  idempotency_key: string;
  /** How long the queue keeps retrying before the hourly round is left to deliver. */
  retention_seconds: number;
}

/**
 * The queue between the server's wake hook and its delivery path (root
 * ADR 103 §4): it calls back with each wake-up once it is due, and again
 * after a failure (`src/webhook-wake.ts`).
 */
export interface WakeQueue {
  publish(wake: WebhookWake, schedule: WakeSchedule): Promise<void>;
}
