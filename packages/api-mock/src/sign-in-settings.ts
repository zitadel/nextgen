/**
 * The project settings behind the mock's sign-in answers.
 *
 * A project decides in its user schema, policies and connections what a
 * person can do on its login. The mock keeps no project, so a test, a story or
 * the dev playground says it here with `applySignInSettings(...)`. What it
 * leaves out is as in a new project: `packages/config/defaults` turns passwords
 * and passkeys on and asks a new person for an email address only.
 *
 * Like `branding.ts`, an overlay at module level that every handle shares.
 */
import type {
  CreateSignIn200ActionsItemConnection,
  CreateSignIn200CaptchaProvider,
  CreateSignIn200FieldsItem,
} from "@zitadel/api/generated/model";

/** An identity provider of the project, as the answers name it. */
export type MockProvider = CreateSignIn200ActionsItemConnection;

export interface MockSignInSettings {
  /** Whether people sign in with a password. */
  readonly password: boolean;
  /** How long a new password has to be, in characters. */
  readonly passwordLength: { readonly min: number; readonly max: number };
  /** Whether people sign in with a passkey. */
  readonly passkey: boolean;
  /** The identity providers a person can choose. */
  readonly providers: readonly MockProvider[];
  /** Whether the project asks everybody for a second factor. */
  readonly secondFactor: boolean;
  /** Whether strangers can create an account. */
  readonly signUpOpen: boolean;
  /** What a sign-up asks for besides the password, the login name included. */
  readonly fields: readonly CreateSignIn200FieldsItem[];
  /** The captcha of a sign-up. `turnstile` takes any token. */
  readonly captcha: CreateSignIn200CaptchaProvider;
}

const NEW_PROJECT: MockSignInSettings = {
  password: true,
  passwordLength: { min: 1, max: 64 },
  passkey: true,
  providers: [],
  secondFactor: false,
  signUpOpen: true,
  fields: [{ name: "email", type: "email", required: true, autocomplete: "username" }],
  captcha: "zitadel_pow",
};

let settings = NEW_PROJECT;

/**
 * Sets the project up for what comes next. Every call starts from a new
 * project again, so the settings of an earlier one do not linger.
 */
export function applySignInSettings(changes: Partial<MockSignInSettings>): void {
  settings = { ...NEW_PROJECT, ...changes };
}

/** Goes back to the settings of a new project. */
export function clearSignInSettings(): void {
  settings = NEW_PROJECT;
}

/** The settings that hold right now. */
export function signInSettings(): MockSignInSettings {
  return settings;
}

let finished = false;

/**
 * Makes every sign-in a page resumes one that is done: a person comes back from
 * a provider that signs them in, so the page's first answer is its last. A host
 * that renders the login on the server has to notice that even though nothing
 * on the page listened yet.
 */
export function applyTerminalResume(): void {
  finished = true;
}

/** Goes back to the default: a sign-in that this mock does not know is gone. */
export function clearTerminalResume(): void {
  finished = false;
}

/** Whether a page that resumes a sign-in finds it done. */
export function resumesTerminal(): boolean {
  return finished;
}
