/**
 * What a Liquid template is rendered with.
 *
 * The orchestrator feeds tenant templates a stable projection of the step it
 * shows (`step.ts`). `fields`, `sso_providers`, `client` and the scopes of
 * `consent` carry what the server said under its own generated types.
 *
 * These parts are the orchestrator's own:
 *
 * 1. `errors`: lifted from `step.error`, one string of joined keys, so that
 *    templates iterate over them.
 * 2. `messages`: info banners, such as why the login moved by itself.
 * 3. `identity`: from what the visitor typed, for greeting them by name.
 * 4. `pending_action`: the action a submit in flight was sent with, so only
 *    the control that started it shows progress.
 */
import type { Branding } from "./branding.js";
import type { LoginStep, LoginView } from "./step.js";

export type LoginMessage = {
  level: "info" | "warning";
  text_key: string;
};

export type LoginError = {
  code?: string;
  text_key?: string;
  message?: string;
  /**
   * Supplementary free text shown below the localized body — the provider's
   * own `error_description` on a failed external sign-in, which the catalog
   * cannot localize because it is the vendor's words, not ours.
   */
  detail?: string;
  /** A link about the error (the provider's `error_uri`), rendered when set. */
  uri?: string;
  /**
   * Name of the step field this error targets. When set (and the step renders
   * that field), the template routes the error inline under the control via
   * the `fieldError` filter; when absent it renders in the form-level banner
   * (`formLevelError`). See `localiseErrorKeys` in `liquid.ts`.
   */
  field?: string;
};

export type LoginIdentity = {
  display_name?: string;
  email_address?: string;
  avatar_url?: string;
};

/** The names a template can use. */
export type LiquidContext = {
  step: Pick<LoginStep, "name" | "complete" | "texts">;
  fields: LoginStep["fields"];
  actions: LoginStep["actions"];
  sso_providers: NonNullable<LoginStep["sso_providers"]>;
  challenge: NonNullable<LoginStep["challenge"]> | null;
  /**
   * The account the step signs in to, when the visitor named it on an
   * earlier step (`step.identifier`); the template shows it with a way to
   * change it.
   */
  identifier: NonNullable<LoginStep["identifier"]> | null;
  /**
   * What the visitor is asked to agree to, on the `consent` step shown before
   * an OAuth client that is not the project's own gets its answer: who asks,
   * where the answer goes, and what for.
   */
  consent: NonNullable<LoginStep["consent"]> | null;
  /**
   * The OAuth client whose authorization request the sign-in answers, on
   * every step of it: the application the visitor signs in to. `null` when it
   * answers none. The name is the client's own text, and a first-party client
   * is the only one the project vouches for.
   */
  client: NonNullable<LoginView["client"]> | null;
  messages: readonly LoginMessage[];
  identity: LoginIdentity | null;
  errors: readonly LoginError[];
  branding: Branding | Record<string, never>;
  loading: boolean;
  /**
   * The action of the submit in flight, or `null` when the busy state has no
   * single control behind it (a preview of `loading`). Only that control shows
   * progress.
   */
  pending_action: string | null;
};
