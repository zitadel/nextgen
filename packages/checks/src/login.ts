/**
 * What a login is to the checks: a way to have a made-up person sign up or
 * sign in, and an account of what they met on the way.
 *
 * Everything the checks know apart from this holds for any login: who has to
 * get in, what their session has to hold, what a change takes away. How
 * somebody walks one login is behind {@link Login}. There are three: `flow/`
 * walks the flow stored in `.zitadel/flows/` over the Flow API, `calls/` walks
 * the sign-in calls an app's server makes, and `app/` walks the pages of an
 * app that draws its own login, in a browser.
 */
import { SoftwareAuthenticator } from "./authenticator";
import type { ConfigFacts } from "./configuration";
import type { IdpDouble } from "./idp";
import type { SessionFactor } from "./rules";
import { Persona, type PersonaOptions } from "./values";

/** The throwaway project a run checks on, and the server it lives on. */
export interface CheckTarget {
  baseUrl: string;
  projectId: string;
  projectSecret: string;
  /** The app origin a browser would send; it must be on the project's allowlist. */
  origin: string;
  /** Stops every request when the run is cancelled. */
  signal?: AbortSignal;
  /** The key a browser may name the project with, for an app that needs one. */
  publishableKey?: string;
}

/** A login the checks can walk people through. */
export interface Login {
  /**
   * Makes the login ready for one run. The project exists by then and holds
   * the first configuration of the run; a run applies several, and one opened
   * login serves them all.
   *
   * @param target - The project the people sign in to.
   * @param idp - The stand-in every connection of the project is pointed at.
   */
  open(target: CheckTarget, idp: IdpDouble): Promise<OpenLogin>;
}

/** A login that is ready to be walked. */
export interface OpenLogin {
  walk: Walk;
  /** Gives up what opening it took. */
  close(): Promise<void>;
}

/**
 * Has one person sign up or sign in, choosing what someone who wants
 * `intent` and holds what `person` holds would choose, until they have a
 * session or cannot get any further. `facts` is what the configuration in
 * force says about people, for a login that does not say it itself. It never
 * throws for a login that does not let them in: that is a result.
 */
export type Walk = (
  person: Person,
  intent: JourneyIntent,
  facts: UserFacts,
) => Promise<JourneyResult>;

/** What a configuration says about the people who sign in under it. */
export type UserFacts = Pick<
  ConfigFacts,
  "properties" | "required" | "identifier" | "userType" | "passwordLength" | "connections"
>;

/** A credential a person can hold and a step can ask for. */
export type Credential = "password" | "passkey";

/** What a person can prove themselves with at one moment. */
export type Holds = Record<Credential, boolean>;

/** A person the checks act as, with a software passkey of their own. */
export class Person extends Persona {
  readonly authenticator: SoftwareAuthenticator;
  /** The provider subject this person signs in as, per connection slug. */
  readonly subjects = new Map<string, string>();
  userId: string | undefined;

  constructor(label: string, origin: string, options: PersonaOptions = {}) {
    super(label, options);
    this.authenticator = new SoftwareAuthenticator(origin);
  }

  /** What they hold right now: it grows when a step has them create a passkey or choose a password. */
  holds(): Holds {
    return { password: this.hasPassword(), passkey: this.authenticator.hasCredential() };
  }
}

export interface JourneyIntent {
  purpose: "login" | "register";
  /**
   * Someone new who comes in where people sign in, and not where the sign-up
   * starts: they type who they are into the sign-in (`form`), or take the link
   * it has to the sign-up (`link`). Closing the front door of a sign-up leaves
   * these open.
   */
  from?: "form" | "link";
  /**
   * What someone new means to sign up with, where a login lets people choose.
   * They take the other one only where there is nothing else to do.
   */
  by?: Credential;
  /** Take a skip link on a second-factor step: what someone dodging MFA does. */
  skipSecondFactor?: boolean;
  /** Sign in through this connection when a step offers it. */
  sso?: { slug: string; claims: Record<string, unknown> };
}

/** The step, or the app's page, a walk could not get past, as the person saw it. */
export interface StuckStep {
  step: string;
  /**
   * How the step stopped them. `refused`: the server refused what they did.
   * `nothing`: the step offered nothing they can do. `ended`: the flow ended
   * there without a session. `left`: the only way on led out of what they
   * came for. `provider`: the step asked for a password or a passkey, and
   * they came for a provider no step before it had offered.
   *
   * On an app's pages also: `unmoved`: the page did not react to what they
   * did. `circles`: it led back to where they had been. `crashed`: the app
   * answered with a server error. `lost`: Zitadel signed them in and the app
   * does not know them. `outside`: the app lets them in, and Zitadel has no
   * session for them.
   */
  why:
    | "refused"
    | "nothing"
    | "ended"
    | "left"
    | "provider"
    | "unmoved"
    | "circles"
    | "crashed"
    | "lost"
    | "outside";
  /** The fields the step asked for, by name. */
  fields: string[];
  /** What the step offered. */
  offers: { name: string; kind: string }[];
  /** What the step asked for that the person does not have. */
  lacks: Credential[];
  /** The server's reason, when it refused what the person did. */
  error?: string;
}

export interface JourneyResult {
  ok: boolean;
  /** Step names in the order the person saw them, with the action taken. */
  trail: string[];
  failure?: string;
  /**
   * How a walk that is not `ok` stopped. `refused`: the server said no, on a
   * step or when the flow was started. `stuck`: a step offered nothing this
   * person can do, or the flow ended without a session. `broken`: anything
   * else, such as a server error, which says nothing about the person.
   */
  stopped?: "refused" | "stuck" | "broken";
  /**
   * Set on a walk that was refused or stuck for a reason that does not say
   * whether people like this may get in: a name that is taken, a value the
   * login did not like, a page that went round in circles. It is still a
   * failure for whoever has to get in, and it proves nothing about whoever
   * has to stay out.
   */
  inconclusive?: true;
  /** Whether the person got a session, even one that is not what they came for. */
  signedIn: boolean;
  /**
   * What proved the session Zitadel gave out on a walk that is not
   * `signedIn`: the app lost it, or turned them away all the same. Whoever
   * has to stay out did not.
   */
  session?: SessionFactor[];
  /** The purpose no flow serves, when the server would not start one for it. */
  closed?: "login" | "register";
  userId?: string;
  /** What the session holds, as the handoff exchange reports it. */
  factors: SessionFactor[];
  /** Fields the person had to type, by the step that asked: prefilled ones excluded. */
  asked: Map<string, string>;
  /** What the person came to hold on the way: a passkey they created, a password they chose. */
  enrolled: Credential[];
  /** The step whose skip link the person took, when `skipSecondFactor` found one. */
  skippedAt?: string;
  /** The step that refused to let the person on, and the server's reason. */
  refusal?: { step: string; error: string };
  /** Where the walk stopped, for a report to explain. */
  stuck?: StuckStep;
}
