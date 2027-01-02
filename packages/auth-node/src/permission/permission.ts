import type { ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelRole, ZitadelScope, ZitadelTeamId } from "../identifier/identifier.ts";
import type { ZitadelCallOptions } from "../port/port.ts";

/**
 * One action on an object, such as `read`.
 *
 * @example
 * ```ts
 * const action = ZitadelAction.from("orders:read");
 * ```
 */
export class ZitadelAction {
  readonly kind: "action" = "action";
  readonly value: string;

  private constructor(value: string) {
    this.value = value;
    Object.freeze(this);
  }

  /**
   * @throws ZitadelAuthError `config_invalid` for an empty name.
   */
  static from(value: string): ZitadelAction {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "action" });
    }
    return new ZitadelAction(value);
  }

  equals(other: ZitadelAction): boolean {
    return other.value === this.value;
  }

  toString(): string {
    return this.value;
  }
}

/**
 * One object, such as document 42.
 *
 * @example
 * ```ts
 * const object = new ZitadelObjectRef("order", "1");
 * ```
 */
export class ZitadelObjectRef {
  readonly type: string;
  readonly id: string;

  constructor(type: string, id: string) {
    if (type === "" || id === "") {
      throw new ZitadelAuthError("config_invalid", { field: "object" });
    }
    this.type = type;
    this.id = id;
    Object.freeze(this);
  }
}

/**
 * What a question asks about.
 */
export type ZitadelSubject = ZitadelRole | ZitadelScope | ZitadelAction;

/**
 * One authorization question.
 */
export interface ZitadelQuestion {
  readonly principal: ZitadelPrincipal;
  readonly subject: ZitadelSubject;
  /**
   * Only an action can have an object.
   */
  readonly object?: ZitadelObjectRef | undefined;
  /**
   * The team in which a role must be held. Default: the team of the principal.
   */
  readonly team?: ZitadelTeamId | undefined;
}

/**
 * Yes or no, with a reason.
 */
export interface ZitadelAnswer {
  readonly allowed: boolean;
  readonly reason?: string | undefined;
}

/**
 * Answers questions about its own kind of subject.
 */
export interface ZitadelDecider {
  /**
   * The kinds of subject that it answers. A decider without it answers actions.
   */
  readonly answers?: readonly ZitadelSubject["kind"][] | undefined;

  decide(
    questions: readonly ZitadelQuestion[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]>;
}

const no = (reason: string): ZitadelAnswer => ({ allowed: false, reason });

/**
 * Answers from the roles of the principal in the team.
 *
 * @example
 * ```ts
 * const decider = new ZitadelRoleDecider();
 * ```
 */
export class ZitadelRoleDecider implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][] = ["role"];

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    return questions.map(({ principal, subject, team }) => {
      if (subject.kind !== "role") {
        throw new ZitadelAuthError("config_invalid", { field: "decider" });
      }
      return principal.holds(subject, team) ? { allowed: true } : no("role missing");
    });
  }
}

/**
 * Answers from the scopes of the principal.
 *
 * @example
 * ```ts
 * const decider = new ZitadelScopeDecider();
 * ```
 */
export class ZitadelScopeDecider implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][] = ["scope"];

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    return questions.map(({ principal, subject }) => {
      if (subject.kind !== "scope") {
        throw new ZitadelAuthError("config_invalid", { field: "decider" });
      }
      return principal.hasScope(subject) ? { allowed: true } : no("scope missing");
    });
  }
}

/**
 * Sends each question to the first decider of its kind. A question that no
 * decider can answer denies with `config_invalid`.
 *
 * @example
 * ```ts
 * const answers = await permissions.decide(questions);
 * ```
 */
export class ZitadelPermissions implements ZitadelDecider {
  readonly #deciders: readonly ZitadelDecider[];

  constructor(
    deciders: readonly ZitadelDecider[] = [new ZitadelRoleDecider(), new ZitadelScopeDecider()],
  ) {
    this.#deciders = deciders;
  }

  /**
   * True if a decider answers this kind of subject.
   */
  canAnswer(kind: ZitadelSubject["kind"]): boolean {
    return this.#find(kind) !== undefined;
  }

  /**
   * True if a decider that the application wrote answers this kind of subject.
   *
   * @internal
   */
  answersCustom(kind: ZitadelSubject["kind"]): boolean {
    const decider = this.#find(kind);
    return (
      decider !== undefined &&
      !(decider instanceof ZitadelRoleDecider) &&
      !(decider instanceof ZitadelScopeDecider)
    );
  }

  /**
   * False if the decider of this kind ignores the team of a question.
   *
   * @internal
   */
  readsTeam(kind: ZitadelSubject["kind"]): boolean {
    return !(this.#find(kind) instanceof ZitadelScopeDecider);
  }

  async decide(
    questions: readonly ZitadelQuestion[],
    options?: ZitadelCallOptions,
  ): Promise<readonly ZitadelAnswer[]> {
    const groups = new Map<ZitadelDecider, number[]>();
    questions.forEach((question, index) => {
      const { subject, object } = question;
      const decider = this.#find(subject.kind);
      if (decider === undefined || (object !== undefined && subject.kind !== "action")) {
        throw new ZitadelAuthError("config_invalid", { field: "decider" });
      }
      groups.set(decider, [...(groups.get(decider) ?? []), index]);
    });
    const answers: ZitadelAnswer[] = questions.map(() => no("no answer"));
    for (const [decider, indexes] of groups) {
      const found = await decider.decide(
        indexes.map((index) => questions[index] as ZitadelQuestion),
        options,
      );
      if (found.length !== indexes.length) {
        throw new ZitadelAuthError("server_refused", {});
      }
      indexes.forEach((index, position) => {
        // Only a true `allowed` allows, so an odd answer denies.
        const answer = found[position];
        answers[index] =
          answer?.allowed === true
            ? answer
            : { allowed: false, reason: answer?.reason ?? "no answer" };
      });
    }
    return answers;
  }

  #find(kind: ZitadelSubject["kind"]): ZitadelDecider | undefined {
    return this.#deciders.find((decider) => (decider.answers ?? ["action"]).includes(kind));
  }
}
