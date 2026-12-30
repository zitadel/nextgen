import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { CheckTarget } from "../login";
import type { PowChallenge } from "../pow";
import type { WireSession } from "../session";
import type { AskedField } from "../values";

/** One thing the person can do next, as far as the walk reads it. */
export interface SignInAction {
  type: string;
  /** What the browser needs for a passkey. */
  options?: Record<string, unknown>;
  /** The login name to ask for with a password. */
  identifier?: AskedField;
  /** How long a new password has to be. */
  password_length?: { min: number; max: number };
  /** The provider of a `redirect`. */
  connection?: { slug: string };
  url?: string;
  set_cookie?: string;
}

/** Where a sign-in stands: the answer of every sign-in call. */
export interface SignInAnswer {
  attempt_id: string;
  state: "in_progress" | "done";
  actions: SignInAction[];
  /** What to ask the person for. */
  fields?: AskedField[];
  captcha?: { provider: string; challenge?: PowChallenge };
  session?: WireSession;
}

export interface SignInStep {
  identifier?: string;
  password?: string;
  passkey?: Record<string, unknown>;
  redirect?: { connection: string; return_to: string };
  attributes?: Record<string, unknown>;
}

export interface SignUp {
  schema?: string;
  attempt_id?: string;
  attributes?: Record<string, unknown>;
  password?: string;
  captcha?: string;
}

/** Everything the walk has an answer to, so that a server leaves nothing out. */
const CAN = ["password", "passkey", "passkey_register", "redirect", "collect"];

/**
 * The calls an app's server makes for the person in front of its login
 * (`createSignIn`, `verifySignIn`, `createSignUp`), made the way it makes them:
 * with the project secret, for the app's origin.
 */
export class SignInCalls {
  /**
   * Whether the server lets a page say what it can show, `can`. One that does
   * not refuses the field, and knows no identity providers either.
   */
  private takesCan = true;

  readonly target: CheckTarget;

  constructor(target: CheckTarget) {
    this.target = target;
  }

  /** Whether the server's sign-in calls can send people to an identity provider. */
  get knowsProviders(): boolean {
    return this.takesCan;
  }

  /** Begins a sign-in: what can this person do? */
  signIn(): Promise<SignInAnswer> {
    return this.begin("/sign_ins", {});
  }

  /** Begins a sign-up: what does the page have to show? */
  signUp(schema?: string): Promise<SignInAnswer> {
    return this.begin("/sign_ups", schema ? { schema } : {});
  }

  /** Creates the account from what the person entered. */
  createAccount(entered: SignUp): Promise<SignInAnswer> {
    return this.call("/sign_ups", entered);
  }

  /** Takes a sign-in further; without a step it says where the sign-in stands. */
  verify(attempt: string, step: SignInStep = {}): Promise<SignInAnswer> {
    return this.call(`/sign_ins/${encodeURIComponent(attempt)}/verify`, step);
  }

  private async begin(path: string, body: object): Promise<SignInAnswer> {
    if (this.takesCan) {
      try {
        return await this.call(path, { ...body, can: CAN });
      } catch (error) {
        if (!(error instanceof SignInCallError) || error.status !== 400) {
          throw error;
        }
      }
      const answer = await this.call(path, body);
      this.takesCan = false;
      return answer;
    }
    return this.call(path, body);
  }

  private async call(path: string, body: object): Promise<SignInAnswer> {
    const { baseUrl, projectId, projectSecret, origin, signal } = this.target;
    const response = await fetch(
      `${apiBaseUrl(baseUrl)}/projects/${encodeURIComponent(projectId)}${path}`,
      {
        method: "POST",
        headers: {
          "content-type": "application/json",
          authorization: `Bearer ${projectSecret}`,
        },
        body: JSON.stringify({ origin, ...body }),
        signal,
      },
    );
    const answer = (await response.json().catch(() => undefined)) as
      | (SignInAnswer & { code?: string; message?: string })
      | undefined;
    if (!response.ok || !answer) {
      throw new SignInCallError(response.status, answer?.code, answer?.message);
    }
    return answer;
  }
}

/** A sign-in call the server did not take. */
export class SignInCallError extends Error {
  readonly status: number;
  /** What the server names the refusal, such as `sign_up.closed`. */
  readonly code: string | undefined;
  /** Whether it was no answer to this person: the server broke, or had enough requests for now. */
  readonly broken: boolean;

  constructor(status: number, code?: string, message?: string) {
    super(
      code
        ? `${message ?? "no reason given"} (${code})`
        : `the server answered ${status} without a reason`,
    );
    this.name = "SignInCallError";
    this.status = status;
    this.code = code;
    this.broken = status >= 500 || status === 429;
  }
}
