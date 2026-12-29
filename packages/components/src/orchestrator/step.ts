/**
 * What `<zitadel-login>` shows: one screen at a time, called a step.
 *
 * The server knows no screens. It answers what the person can do next, and
 * `sign-in-driver.ts` turns that into the steps below, which the templates
 * render. The names here are the login's own contract with its templates and
 * with the `zitadel-login-step` event; whatever the server says about a field,
 * a provider or a scope is its generated type.
 */
import type {
  CreateSignIn200,
  CreateSignIn200ActionsItemConnection,
  CreateSignIn200ActionsItemScopesItem,
  CreateSignIn200FieldsItem,
  CreateSignIn200RequestedBy,
} from "@zitadel/api/generated/model";

/** Whether the person signs in or creates an account. */
export type LoginPurpose = "login" | "register";

/** One input of a step, with the key of its label. */
export type LoginField = CreateSignIn200FieldsItem & { text_key: string };

/** Something the person can press. */
export type LoginAction = {
  /** What the template and the tests know the button by. */
  name: string;
  /** `submit` sends the fields, `passkey` and `passkey_register` run a ceremony, `back` returns to the screen before, and `navigate` is any other. */
  kind: "submit" | "passkey" | "passkey_register" | "navigate" | "back";
  /** The step's main action, which Enter triggers. */
  primary?: boolean;
  text_key: string;
};

/** A provider the person can sign in with. Its `id` is the connection's slug. */
export type LoginProvider = Omit<CreateSignIn200ActionsItemConnection, "slug"> & { id: string };

/** A passkey prompt to open. `<zl-passkey>` opens it as soon as it is drawn. */
type LoginChallenge = {
  /** Names this prompt, so an answer to an earlier one is told apart. */
  challenge_id: string;
  method: "passkey" | "passkey_register";
  options: Record<string, unknown>;
};

/** One thing an application asks for, with the key of its line. */
export type LoginConsentScope = CreateSignIn200ActionsItemScopesItem & { text_key: string };

/** What an application asks the person to allow. */
type LoginConsent = {
  client: CreateSignIn200RequestedBy;
  /** The API the application wants a token for, when it names one. */
  resource?: string;
  scopes: LoginConsentScope[];
};

/** One screen of the login. */
export type LoginStep = {
  /**
   * Which screen it is: `identifier`, `password`, `passkey-first`, `passkey`,
   * `passkey-enroll`, `register`, `register-password`, `register-passkey`,
   * `register-sso`, `sso-conflict`, `sso-again`, `consent` or `done`.
   */
  name: string;
  purpose: LoginPurpose;
  texts: { title_key: string; description_key: string };
  fields: LoginField[];
  actions: LoginAction[];
  /** The account the person named on an earlier screen. */
  identifier?: { value: string; autocomplete: string };
  sso_providers?: LoginProvider[];
  challenge?: LoginChallenge;
  consent?: LoginConsent;
  /** Why the login moved to this screen by itself, as a text key. */
  notice?: string;
  /** What went wrong, as text keys joined with `"; "`. */
  error?: string;
  /** The provider's page to send the browser to. */
  redirect_url?: string;
  /** Set once the login is over: leave for `redirect_uri`, or show this step. */
  complete?: "redirect" | "show";
};

/** A step and what belongs to the login around it. */
export type LoginView = {
  step: LoginStep;
  /** The application the person signs in to, when one sent them here. */
  client?: CreateSignIn200RequestedBy;
  branding?: CreateSignIn200["branding"];
  /** The provider to go to without a click, when the application asks for it. */
  sso_hint?: string;
  /** Where to send the browser when an application asked for this sign-in. */
  redirect_uri?: string;
  handoff_token?: string;
  handoff_token_expires_at?: string;
  /** What the call failed with, when the step could stay and only says that something went wrong. */
  cause?: unknown;
};
