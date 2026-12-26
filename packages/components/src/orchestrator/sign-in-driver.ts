/**
 * Walks a person through a sign-in or a sign-up with the three sign-in calls.
 *
 * The server answers what the person can do next (`actions`) and never which
 * screen to show. This class picks the screen: it asks for the login name
 * before the password, keeps what was typed until the call that needs it, and
 * puts a refusal into words. It holds no rule of its own. A screen it could
 * leave out changes the look, and what has to happen is the server's say on
 * every call.
 *
 * It draws nothing and touches no page. `<zitadel-login>` renders the views it
 * returns.
 */
import type {
  CreateSignIn200,
  CreateSignIn200ActionsItem,
  CreateSignIn200FieldsItem,
  CreateSignInBody,
  CreateSignInBodyCanItem,
  CreateSignUpBody,
} from "@zitadel/api/generated/model";
import {
  AttAlreadyHandedOffError,
  AttInvalidStateError,
  AttNotFoundError,
  AttSsoStateInvalidError,
  AttStaleChallengeError,
  AttUnmetAuthenticationRequirementsError,
  RelRevokedError,
  ReqInvalidError,
  SignInConsentScopesInvalidError,
  SignInNoAccountError,
  SignInProviderCancelledError,
  SignInProviderAccountMismatchError,
  SignInProviderDataRejectedError,
  SignInProviderFailedError,
  SignInRefusedError,
  SignUpCaptchaRefusedError,
  SignUpClosedError,
  SignUpRateLimitedError,
  UserAlreadyExistsError,
  UserConflictError,
  UserPasswordEmptyError,
  UserPasswordPolicyViolationError,
  UserPasswordTooLongError,
} from "@zitadel/api/generated/errors";
import { ApiError, NetworkError } from "@zitadel/api/runtime/fetch";

import type { SignInCalls } from "./api-client.js";
import { solveSignupPow, stopIfAborted } from "./signup-pow.js";
import type {
  LoginAction,
  LoginField,
  LoginProvider,
  LoginPurpose,
  LoginStep,
  LoginView,
} from "./step.js";

/** The action a provider's button submits. */
export const SSO_ACTION = "sso";

/** The name of the password input, on every screen that has one. */
export const PASSWORD_FIELD = "password";

/**
 * What this login has a screen for. The server lists no other action, and
 * refuses a sign-in that would need one. `skip` is the one that is optional:
 * a page that names it asks to be offered a passkey after a password.
 */
const CAN: readonly CreateSignInBodyCanItem[] = [
  "password",
  "passkey",
  "passkey_register",
  "redirect",
  "collect",
  "consent",
];

/**
 * How long the options for a new passkey are used before they are asked for
 * again. The server takes an answer for five minutes, and an answer that comes
 * too late leaves the person with a passkey that opens nothing.
 */
const NEW_PASSKEY_OPTIONS_MS = 4 * 60_000;

/** How the login looks and where it starts. None of it changes a rule. */
export interface SignInDriverOptions {
  /** The screen to open with. */
  readonly purpose: LoginPurpose;
  /** `two` asks for the login name before the password, `one` for both at once. */
  readonly steps: "one" | "two";
  /** The way to sign in that is offered first, where the project has both. */
  readonly first: "password" | "passkey";
  /** Whether somebody without a passkey is asked to add one, which they can skip. */
  readonly offerPasskey: boolean;
  /** The login name to fill in. */
  readonly accountName: string;
  /** The user schema a new account gets. Empty when the project has one. */
  readonly userSchema: string;
  /** The authorization request an application sent the person here with. */
  readonly authRequest: string;
  /** Gets the token of a captcha widget the app shows itself. */
  readonly solveCaptcha?: () => Promise<string>;
}

/** This browser could not solve the captcha of a sign-up. */
class CaptchaFailure extends Error {
  constructor(options: ErrorOptions) {
    super("The captcha of the sign-up could not be solved.", options);
    this.name = "CaptchaFailure";
  }
}

/** What the person did on the step they were shown. */
export interface StepInput {
  /**
   * Reads the values of the step's fields, by name. A sign-up reads them again
   * when its captcha is solved, since the person can still edit them until then.
   */
  readonly fields?: () => Readonly<Record<string, unknown>>;
  /** What the browser returned for a passkey. */
  readonly passkey?: Record<string, unknown>;
  /** The provider they chose, and the page to come back to. */
  readonly provider?: { readonly id: string; readonly returnTo: string };
  /** The permissions they ticked for an application. */
  readonly scopes?: string[];
  /** Stops a sign-up that is still at its captcha. */
  readonly signal?: AbortSignal;
}

/**
 * A screen between two calls. Without one, the last answer says what to show.
 */
type Screen = "identifier" | "password" | "register" | "register-password";

/** What a view says besides its step. */
interface Saying {
  readonly error?: string;
  readonly notice?: string;
  /** The passkey prompt to open. */
  readonly prompt?: "passkey" | "passkey_register";
  readonly cause?: unknown;
}

/** One sign-in or sign-up, from its first screen to the last. */
export class SignInDriver {
  readonly #calls: SignInCalls;
  readonly #options: SignInDriverOptions;

  #purpose: LoginPurpose;
  #attemptId = "";
  /** The last answer about where the sign-in stands. */
  #answer: CreateSignIn200 = { state: "in_progress", actions: [] };
  /** When {@link #answer} came, by the page's own clock. */
  #answeredAt = 0;
  #screen: Screen | undefined;
  /** Said once and valid until something newer comes: later answers leave them out. */
  #said: Pick<CreateSignIn200, "branding" | "requested_by" | "sign_up_open"> = {};

  /** The login name the person typed, sent with their password. */
  #loginName: string;

  /** What the sign-up page has to show, asked before anybody typed anything. */
  #form: CreateSignIn200 | undefined;
  /** What the person typed on the sign-up page. */
  #attributes: Record<string, unknown> = {};
  /** The sign-up whose account waits for its passkey, to tell it from a changed one. */
  #waiting: string | undefined;
  /** The captcha of {@link #form}, once somebody started to solve it. */
  #captcha:
    | { readonly proof: Promise<string | undefined>; readonly stop: AbortController }
    | undefined;
  /** Whether the captcha was sent and may be used up. */
  #captchaSpent = false;

  /** Counts the passkey prompts, so an answer to an earlier one is told apart. */
  #prompts = 0;
  /** Whether the server lost the sign-in and no call has worked since. */
  #startedOver = false;

  constructor(calls: SignInCalls, options: SignInDriverOptions) {
    this.#calls = calls;
    this.#options = options;
    this.#purpose = options.purpose;
    this.#loginName = options.accountName;
  }

  /** The running sign-in, which a page that comes back from a provider names. */
  get attemptId(): string {
    return this.#attemptId;
  }

  /** Whether the person is signing in or creating an account. */
  get purpose(): LoginPurpose {
    return this.#purpose;
  }

  /** The first screen of a new sign-in or sign-up. */
  async open(): Promise<LoginView> {
    if (this.#purpose === "register") return this.#openSignUp();
    const view = await this.#openSignIn();
    // An application's wishes hold for the first screen only: a person who
    // chose to sign in instead must not land on the sign-up again.
    const wish = this.#answer.start_with;
    if (wish?.sign_up) return this.#openSignUp();
    return wish?.connection ? { ...view, sso_hint: wish.connection } : view;
  }

  /**
   * Where a sign-in stands that this page did not start: the person comes back
   * from a provider, or loaded the page again. One that is gone starts anew.
   *
   * @param attemptId - The sign-in the page's address names.
   * @param purpose - What the person was doing when they left.
   * @returns The screen to show.
   */
  async resume(attemptId: string, purpose: LoginPurpose): Promise<LoginView> {
    this.#purpose = purpose;
    this.#attemptId = attemptId;
    try {
      this.#take(await this.#calls.verify(attemptId, {}));
    } catch (error) {
      const said = providerErrorKey(error);
      if (said) return this.#afterProvider(said);
      if (!isGone(error)) throw error;
      const isOver = error instanceof AttNotFoundError || error instanceof AttAlreadyHandedOffError;
      // It ran out, or was stopped, while the person was away: tell them.
      if (!isOver) return this.#startOver();
      // A page loaded again names a sign-in that ended, which is no news to
      // them. Logged, so an app that passes a wrong id does not get a silent restart.
      console.warn(`[zitadel-login] sign-in ${attemptId} is over; starting a new one.`);
      return this.open();
    }
    return this.#purpose === "register" && this.#asksAnyone() ? this.#openSignUp() : this.#view();
  }

  /**
   * Does what the person asked for.
   *
   * @param action - The name of the action they pressed.
   * @param input - What they typed or chose.
   * @returns The next screen, or the same one with what went wrong.
   * @throws What a call failed with, when no screen can say it.
   */
  async submit(action: string, input: StepInput = {}): Promise<LoginView> {
    try {
      const view = await this.#act(action, input);
      this.#startedOver = false;
      return view;
    } catch (error) {
      try {
        return await this.#explain(error, input);
      } catch (next) {
        // Asking for a new prompt can be how the page learns that it is over.
        if (next === error || !isGone(next)) throw next;
        return this.#startOver();
      }
    }
  }

  /**
   * Starts the built-in captcha of a sign-up before it is needed, so the
   * person does not wait for it. A browser may also refuse to open a passkey
   * prompt that comes too long after the click.
   */
  warmUp(): void {
    if (this.#screen !== "register" && this.#screen !== "register-password") return;
    if (this.#captchaSpent || this.#form?.captcha?.provider !== "zitadel_pow") return;
    void this.#solve().catch(() => undefined);
  }

  /** Stops what still runs. The page is gone. */
  stop(): void {
    this.#captcha?.stop.abort();
  }

  // ─── What each action does ─────────────────────────────────────────────

  async #act(action: string, input: StepInput): Promise<LoginView> {
    if (input.passkey) {
      return this.#verify({ passkey: input.passkey });
    }
    if (input.provider) {
      return this.#leaveForProvider(input.provider);
    }
    switch (action) {
      case "back":
        this.#screen = this.#screen === "register-password" ? "register" : undefined;
        return this.#view();
      case "email_fallback":
        this.#screen = "identifier";
        return this.#view();
      case "register":
        return this.#openSignUp();
      case "sign_in":
        return this.#openSignIn();
      case "skip":
        return this.#verify({ skip: true });
      case "accept":
        return this.#verify({ consent: { decision: "accept", scopes: input.scopes ?? [] } });
      case "deny":
        return this.#verify({ consent: { decision: "deny" } });
      case "passkey":
      case "passkey_register":
        return this.#promptForPasskey(action, input);
      default:
        return this.#submitFields(input);
    }
  }

  async #submitFields(input: StepInput): Promise<LoginView> {
    const fields = input.fields?.() ?? {};
    const password = String(fields[PASSWORD_FIELD] ?? "");
    switch (this.#step().name) {
      case "identifier": {
        const name = this.#find("password")?.identifier?.name ?? "";
        this.#loginName = String(fields[name] ?? "").trim();
        if (password) return this.#verify({ identifier: this.#loginName, password });
        this.#screen = "password";
        return this.#view();
      }
      case "register":
        if (password) return this.#createAccount("password", input);
        this.#attributes = attributesOf(this.#form?.fields ?? [], fields);
        this.#screen = "register-password";
        return this.#view();
      case "register-password":
        return this.#createAccount("password", input);
      case "register-sso":
        return this.#verify({ attributes: attributesOf(this.#answer.fields ?? [], fields) });
      default: {
        // The server names the login name only where it wants it back.
        const identifier = this.#find("password")?.identifier;
        const name = identifier && (identifier.read_only ? identifier.value : this.#loginName);
        return this.#verify({ ...(name ? { identifier: name } : {}), password });
      }
    }
  }

  async #promptForPasskey(
    prompt: "passkey" | "passkey_register",
    input: StepInput,
  ): Promise<LoginView> {
    if (prompt === "passkey_register" && this.#screen === "register") {
      const attributes = attributesOf(this.#form?.fields ?? [], input.fields?.() ?? {});
      if (this.#waiting !== JSON.stringify(attributes)) {
        return this.#createAccount("passkey", input);
      }
    }
    const isNew = prompt === "passkey_register";
    const old = performance.now() - this.#answeredAt > NEW_PASSKEY_OPTIONS_MS;
    if (!this.#find(prompt)?.options || (isNew && old)) await this.#refresh();
    return this.#view({ prompt });
  }

  async #leaveForProvider({ id, returnTo }: { id: string; returnTo: string }): Promise<LoginView> {
    const answer = await this.#calls.verify(this.#attemptId, {
      redirect: { connection: id, return_to: returnTo },
    });
    // The answer has nothing but the address, so the last one stays: it is
    // still what a person who comes back without the provider can do.
    const url = answer.actions.find((action) => action.type === "redirect")?.url;
    const view = this.#view();
    return { ...view, step: { ...view.step, ...(url ? { redirect_url: url } : {}) } };
  }

  async #verify(body: Parameters<SignInCalls["verify"]>[1]): Promise<LoginView> {
    this.#take(await this.#calls.verify(this.#attemptId, body));
    return this.#view();
  }

  /** Asks again what the person can do, with new options for a passkey. */
  async #refresh(): Promise<void> {
    this.#take(await this.#calls.verify(this.#attemptId, {}));
  }

  // ─── Opening ───────────────────────────────────────────────────────────

  /** The first call of either kind says who asked and what this page can draw. */
  #first(): Pick<CreateSignInBody & CreateSignUpBody, "can" | "auth_request_id"> {
    const { authRequest, offerPasskey } = this.#options;
    const can = [...CAN, ...(offerPasskey ? (["skip"] as const) : [])];
    return { can, ...(authRequest ? { auth_request_id: authRequest } : {}) };
  }

  async #openSignIn(saying: Saying = {}): Promise<LoginView> {
    this.#captcha?.stop.abort();
    this.#purpose = "login";
    this.#screen = undefined;
    this.#take(await this.#calls.signIn(this.#first()));
    return this.#view(saying);
  }

  async #openSignUp(saying: Saying = {}): Promise<LoginView> {
    try {
      await this.#askSignUpForm();
    } catch (error) {
      if (!(error instanceof SignUpClosedError)) throw error;
      return this.#openSignIn({ error: "error.sign_up_closed" });
    }
    this.#purpose = "register";
    this.#screen = "register";
    return this.#view(saying);
  }

  /** Asks what the sign-up page has to show. It comes with a new captcha. */
  async #askSignUpForm(): Promise<void> {
    const { userSchema } = this.#options;
    const form = await this.#calls.signUp({
      ...this.#first(),
      ...(userSchema ? { schema: userSchema } : {}),
    });
    this.#captcha?.stop.abort();
    this.#captcha = undefined;
    this.#captchaSpent = false;
    this.#waiting = undefined;
    this.#form = form;
    this.#take(form);
  }

  // ─── Creating an account ───────────────────────────────────────────────

  /**
   * Creates the account, or asks for its passkey when there is no password.
   * The proof of a captcha is good for a short time and once, so one that the
   * server refuses is solved again before the person hears about it.
   */
  async #createAccount(credential: "password" | "passkey", input: StepInput): Promise<LoginView> {
    if (this.#captchaSpent) await this.#askSignUpForm();
    let answer: CreateSignIn200;
    try {
      answer = await this.#sendAccount(credential, input);
    } catch (error) {
      if (!(error instanceof SignUpCaptchaRefusedError)) throw error;
      await this.#askSignUpForm();
      answer = await this.#sendAccount(credential, input);
    }
    this.#take(answer);
    if (credential === "password") return this.#view();
    this.#waiting = JSON.stringify(this.#attributes);
    return this.#view({ prompt: "passkey_register" });
  }

  async #sendAccount(
    credential: "password" | "passkey",
    { fields, signal }: StepInput,
  ): Promise<CreateSignIn200> {
    const captcha = await abortable(this.#solve(), signal);
    // The last moment a person who goes back can stop the sign-up.
    stopIfAborted(signal);
    const values = fields?.() ?? {};
    if (this.#screen === "register") {
      this.#attributes = attributesOf(this.#form?.fields ?? [], values);
    }
    this.#captchaSpent = true;
    try {
      return await this.#calls.signUp({
        attempt_id: this.#attemptId,
        attributes: this.#attributes,
        ...(credential === "password" ? { password: String(values[PASSWORD_FIELD] ?? "") } : {}),
        ...(captcha ? { captcha } : {}),
      });
    } catch (error) {
      // The server looks at the captcha last. What it refuses before that
      // leaves the proof good for the next try.
      if (error instanceof ApiError && error.status === 400) this.#captchaSpent = false;
      throw error;
    }
  }

  #solve(): Promise<string | undefined> {
    if (!this.#captcha) {
      const stop = new AbortController();
      const captcha = { proof: this.#solveCaptcha(stop.signal), stop };
      this.#captcha = captcha;
      // A failed one is not kept: the next try starts from the beginning.
      captcha.proof.catch(() => {
        if (this.#captcha === captcha) this.#captcha = undefined;
      });
    }
    return this.#captcha.proof;
  }

  async #solveCaptcha(signal: AbortSignal): Promise<string | undefined> {
    const captcha = this.#form?.captcha;
    if (!captcha) return undefined;
    try {
      if (captcha.provider === "zitadel_pow" && captcha.challenge) {
        return await solveSignupPow(captcha.challenge, signal);
      }
      if (this.#options.solveCaptcha) return await this.#options.solveCaptcha();
      throw new Error(
        `<zitadel-login> cannot show the project's captcha (${captcha.provider}). Show its widget ` +
          "in your page and set the `solveCaptcha` property to a function that resolves with its token.",
      );
    } catch (cause) {
      stopIfAborted(signal);
      throw new CaptchaFailure({ cause });
    }
  }

  // ─── Keeping the answer ────────────────────────────────────────────────

  #take(answer: CreateSignIn200): void {
    this.#answer = answer;
    this.#answeredAt = performance.now();
    this.#attemptId = answer.attempt_id ?? "";
    const { branding, requested_by, sign_up_open } = answer;
    this.#said = {
      ...this.#said,
      ...(branding ? { branding } : {}),
      ...(requested_by ? { requested_by } : {}),
      ...(sign_up_open === undefined ? {} : { sign_up_open }),
    };
    if (!this.#asksAnyone()) this.#screen = undefined;
  }

  /**
   * Whether the server still knows nobody. Only then do the screens between
   * two calls apply: about a person who is known, it says what is missing.
   */
  #asksAnyone(): boolean {
    const { state, reason, actions } = this.#answer;
    const personal = ["collect", "consent", "skip"];
    return (
      state !== "done" &&
      reason === undefined &&
      !actions.some((action) => personal.includes(action.type))
    );
  }

  #find(type: CreateSignIn200ActionsItem["type"]): CreateSignIn200ActionsItem | undefined {
    return this.#answer.actions.find((action) => action.type === type);
  }

  // ─── Drawing the screen ────────────────────────────────────────────────

  #view({ error, notice, prompt, cause }: Saying = {}): LoginView {
    const { state, redirect_to, handoff_token, handoff_token_expires_at } = this.#answer;
    const { branding, requested_by } = this.#said;
    const step = this.#step();
    const options = prompt && this.#find(prompt)?.options;
    if (prompt && options) {
      this.#prompts += 1;
      step.challenge = {
        challenge_id: `${this.#attemptId}:${this.#prompts}`,
        method: prompt,
        options: options as Record<string, unknown>,
      };
    }
    if (error) step.error = error;
    if (notice) step.notice = notice;
    return {
      step,
      ...(requested_by ? { client: requested_by } : {}),
      ...(branding ? { branding } : {}),
      ...(cause === undefined ? {} : { cause }),
      ...(state === "done"
        ? { redirect_uri: redirect_to, handoff_token, handoff_token_expires_at }
        : {}),
    };
  }

  #step(): LoginStep {
    if (this.#answer.state === "done") {
      const complete = this.#answer.redirect_to ? "redirect" : "show";
      return { ...this.#screenNamed("done"), complete };
    }
    if (this.#screen === "register") return this.#registerStep();
    if (this.#screen === "register-password") return this.#registerPasswordStep();
    if (this.#find("consent")) return this.#consentStep();
    if (this.#find("collect")) {
      const fields = (this.#answer.fields ?? []).map((field) => labelled("register-sso", field));
      return this.#screenNamed("register-sso", { fields, actions: [submit("register-sso")] });
    }
    if (this.#find("skip")) {
      return this.#newPasskeyStep("register-passkey", button("register-passkey", "skip"));
    }
    if (this.#answer.reason) return this.#knownPersonStep();
    if (this.#screen === "password") return this.#passwordStep();
    return this.#startStep();
  }

  /** The first screen of a sign-in, before anybody is known. */
  #startStep(): LoginStep {
    const password = this.#find("password");
    const hasPasskey = this.#find("passkey") !== undefined;
    const register = this.#said.sign_up_open
      ? [button("identifier", "register", "identifier.action.register.link")]
      : [];
    const passkeyFirst = hasPasskey && (!password || this.#options.first === "passkey");

    if (passkeyFirst && this.#screen !== "identifier") {
      const actions = [
        button("passkey-first", "passkey", undefined, true),
        ...(password ? [button("passkey-first", "email_fallback")] : []),
        ...register,
      ];
      return this.#screenNamed("passkey-first", { actions, sso_providers: this.#providers() });
    }

    const one = this.#options.steps === "one";
    return this.#screenNamed("identifier", {
      fields: password?.identifier
        ? [
            this.#prefilled(labelled("identifier", password.identifier)),
            ...(one ? [passwordField("identifier", "current-password")] : []),
          ]
        : [],
      actions: [
        ...(password ? [submit("identifier", one ? undefined : "identifier.action.continue")] : []),
        ...(hasPasskey ? [button("identifier", "passkey")] : []),
        ...register,
        ...(passkeyFirst ? [back("identifier")] : []),
      ],
      sso_providers: this.#providers(),
    });
  }

  /** The password of the login name the person just typed. */
  #passwordStep(): LoginStep {
    const offersPasskey = this.#options.first === "passkey" && this.#find("passkey") !== undefined;
    return this.#screenNamed("password", {
      fields: [passwordField("password", "current-password")],
      identifier: { value: this.#loginName, autocomplete: "username" },
      actions: [
        submit("password", "password.action.signin"),
        ...(offersPasskey ? [button("password", "passkey")] : []),
        back("password"),
      ],
    });
  }

  /**
   * What is missing from a person who is known: a second factor, the proof
   * that the account a provider named is theirs, or that they are still here.
   */
  #knownPersonStep(): LoginStep {
    const password = this.#find("password");
    const hasPasskey = this.#find("passkey") !== undefined;
    if (!password && !hasPasskey && this.#find("passkey_register")) {
      return this.#newPasskeyStep("passkey-enroll", BACK_TO_SIGN_IN);
    }
    const name =
      this.#answer.reason === "account_exists"
        ? "sso-conflict"
        : password
          ? "password"
          : hasPasskey
            ? "passkey"
            : "sso-again";
    const known = password?.identifier?.value;
    return this.#screenNamed(name, {
      fields: password ? [passwordField(name, "current-password")] : [],
      ...(known ? { identifier: { value: known, autocomplete: "username" } } : {}),
      actions: [
        ...(password
          ? [submit(name, name === "password" ? "password.action.signin" : undefined)]
          : []),
        ...(hasPasskey ? [button(name, "passkey", undefined, !password)] : []),
        BACK_TO_SIGN_IN,
      ],
      sso_providers: this.#providers(),
    });
  }

  #newPasskeyStep(name: string, other: LoginAction): LoginStep {
    return this.#screenNamed(name, {
      actions: [button(name, "passkey_register", undefined, true), other],
    });
  }

  #registerStep(): LoginStep {
    const offered = this.#form?.actions ?? [];
    const password = offered.find((action) => action.type === "password");
    const hasPasskey = offered.some((action) => action.type === "passkey_register");
    const passkeyFirst = hasPasskey && (!password || this.#options.first === "passkey");
    const one = this.#options.steps === "one" && !passkeyFirst;
    const fields = (this.#form?.fields ?? []).map((field) =>
      this.#prefilled(labelled("register", field)),
    );
    const withPassword = {
      ...submit("register", one ? undefined : "register.action.password"),
      primary: !passkeyFirst,
    };
    const withPasskey = button(
      "register",
      "passkey_register",
      "register.action.passkey",
      passkeyFirst,
    );
    return this.#screenNamed("register", {
      // Only a provider can open an account here, and it says who the person is.
      fields: password || hasPasskey ? fields : [],
      ...(one && password
        ? { fields: [...fields, passwordField("register", "new-password", password)] }
        : {}),
      actions: [
        ...(password ? [withPassword] : []),
        ...(hasPasskey ? [withPasskey] : []),
        button("register", "sign_in", "register.action.sign_in.link"),
      ],
      sso_providers: this.#providers(offered),
    });
  }

  /** The password of a new account, after the page that asked who it is for. */
  #registerPasswordStep(): LoginStep {
    const name = this.#form?.fields?.find(isLoginName)?.name;
    const value = name === undefined ? undefined : valueAt(this.#attributes, name);
    const password = this.#form?.actions.find((action) => action.type === "password");
    return this.#screenNamed("register-password", {
      fields: [passwordField("register-password", "new-password", password)],
      ...(typeof value === "string" && value
        ? { identifier: { value, autocomplete: "username" } }
        : {}),
      actions: [submit("register-password"), back("register-password")],
    });
  }

  #consentStep(): LoginStep {
    const consent = this.#find("consent");
    const step = this.#screenNamed("consent", {
      actions: [button("consent", "accept", undefined, true), button("consent", "deny")],
    });
    const client = this.#said.requested_by;
    if (!consent || !client) return step;
    return {
      ...step,
      consent: {
        client,
        ...(consent.resource ? { resource: consent.resource } : {}),
        scopes: (consent.scopes ?? []).map((scope) => ({
          ...scope,
          text_key: `consent.scope.${scope.name}`,
        })),
      },
    };
  }

  #providers(
    actions: readonly CreateSignIn200ActionsItem[] = this.#answer.actions,
  ): LoginProvider[] {
    return actions.flatMap(({ type, connection }) => {
      if (type !== "redirect" || !connection) return [];
      const { slug, ...provider } = connection;
      return [{ ...provider, id: slug }];
    });
  }

  /** A login name's field with the one that is known so far, unless it has a value. */
  #prefilled(field: LoginField): LoginField {
    const value = field.value ?? this.#loginName;
    return isLoginName(field) && value ? { ...field, value } : field;
  }

  #screenNamed(name: string, step: Partial<LoginStep> = {}): LoginStep {
    const { sso_providers: providers = [], ...rest } = step;
    const offersOnlyProviders =
      providers.length > 0 && !(step.fields?.length || step.actions?.some((a) => a.primary));
    const variant = offersOnlyProviders ? ".providers" : providers.length > 0 ? ".sso" : "";
    return {
      name,
      purpose: this.#purpose,
      texts: { title_key: `${name}.title`, description_key: `${name}.description${variant}` },
      fields: [],
      actions: [],
      ...rest,
      ...(providers.length > 0 ? { sso_providers: providers } : {}),
    };
  }

  // ─── Saying what went wrong ────────────────────────────────────────────

  /**
   * The screen that says why a call failed. What no screen can say is thrown
   * on: a page that is not allowed to sign people in, for example.
   */
  async #explain(error: unknown, input: StepInput): Promise<LoginView> {
    if (error instanceof DOMException && error.name === "AbortError") throw error;
    if (isGone(error)) return this.#startOver();
    if (error instanceof SignUpClosedError) {
      return this.#openSignIn({ error: "error.sign_up_closed" });
    }
    if (error instanceof SignInRefusedError || error instanceof AttStaleChallengeError) {
      return this.#explainRefusal(error, input);
    }
    if (error instanceof AttUnmetAuthenticationRequirementsError) {
      await this.#refresh();
      return this.#view({ error: "error.unmet_authentication_requirements" });
    }
    if (error instanceof UserAlreadyExistsError || error instanceof UserConflictError) {
      return this.#explainTaken(error);
    }
    const provider = providerErrorKey(error);
    if (provider) return this.#view({ error: provider });
    if (error instanceof SignInConsentScopesInvalidError) {
      return this.#view({ error: "error.consent_scopes_invalid", cause: error });
    }
    if (error instanceof SignUpCaptchaRefusedError || error instanceof CaptchaFailure) {
      // Browsers only do the sums on a secure page.
      const insecure = globalThis.isSecureContext === false;
      const key = insecure ? "error.signup_secure_connection" : "error.signup_check_failed";
      return this.#view({ error: key, cause: error });
    }
    if (error instanceof SignUpRateLimitedError) {
      return this.#view({ error: "error.signup_rate_limited", cause: error });
    }
    const typed = typedValueErrors(error);
    if (typed) {
      // The page before asked for what the server does not take.
      const onPassword = typed.every((key) => key.startsWith(`error.${PASSWORD_FIELD}_`));
      if (this.#screen === "register-password" && !onPassword) this.#screen = "register";
      return this.#view({ error: typed.join("; ") });
    }
    // The server is down, busy or out of reach: what was typed can be sent
    // again. Any other refusal would only repeat itself.
    const busy = error instanceof ApiError && (error.status >= 500 || error.status === 429);
    if (!busy && !(error instanceof NetworkError)) throw error;
    return this.#view({ error: "error.sign_in_server", cause: error });
  }

  async #explainRefusal(error: unknown, input: StepInput): Promise<LoginView> {
    if (!input.passkey) {
      // Nobody hears whether a login name exists. Of a person the server has
      // named, only the password can be wrong.
      const known = this.#answer.reason !== undefined;
      return this.#view({ error: known ? "error.password_incorrect" : "error.sign_in_refused" });
    }
    // The options were for one try.
    await this.#refresh();
    const stale = error instanceof AttStaleChallengeError;
    return this.#view({ error: stale ? "error.passkey_timeout" : "error.passkey_invalid" });
  }

  /**
   * Somebody has the login name already: most likely the person themselves,
   * so they go on to sign in with it.
   */
  async #explainTaken(error: unknown): Promise<LoginView> {
    const name = this.#form?.fields?.find(isLoginName)?.name;
    const taken = errorDetails(error).keys;
    const isLoginNameTaken = name !== undefined && Array.isArray(taken) && taken.includes(name);
    if (this.#purpose !== "register" || !this.#form || !isLoginNameTaken) {
      if (this.#screen === "register-password") this.#screen = "register";
      return this.#view({ error: "error.user_already_exists" });
    }
    const loginName = String(valueAt(this.#attributes, name) ?? "");
    await this.#openSignIn();
    if (this.#asksAnyone() && this.#find("password")) {
      this.#loginName = loginName;
      if (this.#options.steps === "two") this.#screen = "password";
    }
    return this.#view({ notice: "notice.user_already_exists" });
  }

  /** The provider said no, or said something nobody can sign in with. */
  async #afterProvider(error: string): Promise<LoginView> {
    try {
      await this.#refresh();
      // Somebody who is known goes on where they were, whichever page they
      // came from.
      if (this.#purpose === "register" && this.#asksAnyone()) return this.#openSignUp({ error });
      return this.#view({ error });
    } catch (gone) {
      if (!isGone(gone)) throw gone;
      return this.#purpose === "register"
        ? this.#openSignUp({ error })
        : this.#openSignIn({ error });
    }
  }

  /**
   * Starts anew after the server lost the sign-in: it took too long, or
   * another tab finished it. When that happens twice in a row, the browser
   * most likely keeps no cookie for this page, and starting again won't help.
   */
  async #startOver(): Promise<LoginView> {
    const error = this.#startedOver ? "error.sign_in_cookie_missing" : "error.restart_required";
    this.#startedOver = true;
    return this.#purpose === "register" ? this.#openSignUp({ error }) : this.#openSignIn({ error });
  }
}

/** The way out of a screen about a person who is known. It ends their sign-in. */
const BACK_TO_SIGN_IN: LoginAction = {
  name: "sign_in",
  kind: "back",
  text_key: "action.back_to_sign_in",
};

function button(
  step: string,
  name: string,
  textKey = `${step}.action.${name}`,
  primary = false,
): LoginAction {
  const kind = name === "passkey" || name === "passkey_register" ? name : "navigate";
  return { name, kind, text_key: textKey, ...(primary ? { primary } : {}) };
}

function submit(step: string, textKey = `${step}.action.submit`): LoginAction {
  return { name: "submit", kind: "submit", primary: true, text_key: textKey };
}

function back(step: string): LoginAction {
  return { name: "back", kind: "back", text_key: `${step}.action.back` };
}

function labelled(step: string, field: CreateSignIn200FieldsItem): LoginField {
  return { ...field, text_key: `${step}.field.${field.name}` };
}

function passwordField(
  step: string,
  autocomplete: "current-password" | "new-password",
  { password_length: length }: Pick<CreateSignIn200ActionsItem, "password_length"> = {},
): LoginField {
  return {
    name: PASSWORD_FIELD,
    type: "password",
    required: true,
    autocomplete,
    text_key: `${step}.field.${PASSWORD_FIELD}`,
    ...(length ? { validation: { min_length: length.min, max_length: length.max } } : {}),
  };
}

/** Whether a field asks for what the person signs in with. */
function isLoginName(field: Pick<CreateSignIn200FieldsItem, "autocomplete">): boolean {
  return (field.autocomplete ?? "").split(/\s+/).includes("username");
}

/**
 * What the person typed, as the attributes of a user: a number as a number, a
 * dot in a name as a level, and nothing for an input they left empty.
 */
function attributesOf(
  fields: readonly CreateSignIn200FieldsItem[],
  values: Readonly<Record<string, unknown>>,
): Record<string, unknown> {
  const attributes: Record<string, unknown> = {};
  for (const { name, type } of fields) {
    const typed = values[name];
    if (typed === undefined || typed === "") continue;
    const value = type === "number" && typeof typed === "string" ? Number(typed) : typed;
    const path = name.split(".");
    const last = path.pop() ?? name;
    let level = attributes;
    for (const part of path) {
      level[part] ??= {};
      level = level[part] as Record<string, unknown>;
    }
    level[last] = value;
  }
  return attributes;
}

/** The attribute a field's name leads to. */
function valueAt(attributes: Record<string, unknown>, name: string): unknown {
  return name
    .split(".")
    .reduce<unknown>(
      (level, part) => (level as Record<string, unknown> | undefined)?.[part],
      attributes,
    );
}

/** Whether the server no longer knows the sign-in, or would never finish it. */
function isGone(error: unknown): boolean {
  return (
    error instanceof AttNotFoundError ||
    error instanceof AttInvalidStateError ||
    error instanceof AttAlreadyHandedOffError ||
    error instanceof AttSsoStateInvalidError ||
    error instanceof RelRevokedError
  );
}

/** The words for a provider's answer that nobody can sign in with. */
function providerErrorKey(error: unknown): string | undefined {
  if (error instanceof SignInProviderCancelledError) return "error.sso_cancelled";
  if (error instanceof SignInProviderFailedError) return "error.sso_failed";
  if (error instanceof SignInProviderDataRejectedError) return "error.sso_user_cannot_be_created";
  if (error instanceof SignInProviderAccountMismatchError) return "error.sso_account_mismatch";
  if (error instanceof SignInNoAccountError) return "error.sso_creation_disabled";
  // They signed in there again, and the provider does not say that it was now.
  if (error instanceof AttUnmetAuthenticationRequirementsError) {
    return "error.unmet_authentication_requirements";
  }
  // The same answers as for a password, in the words for a provider: the
  // account may not use it, or strangers cannot sign up here.
  if (error instanceof SignInRefusedError) return "error.sso_user_schema_mismatch";
  if (error instanceof SignUpClosedError) return "error.sso_creation_disabled";
  return undefined;
}

/** The keys that say which typed values the server refused, or nothing for another error. */
function typedValueErrors(error: unknown): string[] | undefined {
  if (error instanceof UserPasswordTooLongError) return [`error.${PASSWORD_FIELD}_max_length`];
  if (error instanceof UserPasswordEmptyError) return [`error.${PASSWORD_FIELD}_required`];
  const details = errorDetails(error);
  if (error instanceof UserPasswordPolicyViolationError) {
    const rules = Object.keys((details.violations as Record<string, unknown> | undefined) ?? {});
    return rules.length > 0
      ? rules.map((rule) => `error.${PASSWORD_FIELD}_${rule}`)
      : [`error.${PASSWORD_FIELD}_invalid`];
  }
  if (!(error instanceof ReqInvalidError)) return undefined;
  // Named alone, it is a value the provider vouched for and the person changed.
  if (typeof details.field === "string") return ["error.sso_verified_unique_value_changed"];
  const prefix = "attributes.";
  const names = (Array.isArray(details.fields) ? details.fields : []).filter(
    (path): path is string => typeof path === "string" && path.startsWith(prefix),
  );
  return names.length > 0
    ? names.map((path) => `error.${path.slice(prefix.length)}_invalid`)
    : undefined;
}

/** What an API error says about itself beyond its code. */
export function errorDetails(error: unknown): Record<string, unknown> {
  if (!(error instanceof ApiError)) return {};
  const body = error.body as { details?: { details?: Record<string, unknown> } } | null;
  return body?.details?.details ?? {};
}

/** Settles as `work` does, or fails at once when the person goes back. */
function abortable<T>(work: Promise<T>, signal: AbortSignal | undefined): Promise<T> {
  if (!signal) return work;
  return new Promise((resolve, reject) => {
    const stop = () => {
      try {
        stopIfAborted(signal);
      } catch (error) {
        reject(error);
      }
    };
    stop();
    signal.addEventListener("abort", stop, { once: true });
    work.then(resolve, reject);
  });
}
