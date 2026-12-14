/**
 * The routes of a login flow that end a sign-in without a passkey, which a
 * project requiring `mfa_enabled` refuses (ADR 097).
 *
 * @remarks
 * The server's release check asks only that each purpose reaches a passkey
 * action somewhere, so a route around it, such as a "skip" button, passes the
 * release and fails the user at sign-in. This is a warning and never a
 * refusal, so it is not one of the rules `ZitadelConfig.validate` runs: only
 * publishing says it.
 */

import type { ZitadelConfig } from "@/lib/zitadel/config";
import type { Flow } from "@/lib/zitadel/resources/flows/flow";
import type { Step } from "@/lib/zitadel/resources/flows/step";
import {
  PASSKEY_ACTION_KINDS,
  PASSWORD_FIELD,
  type Transition,
} from "@/lib/zitadel/resources/flows/types";
import type { UserSchema } from "@/lib/zitadel/resources/schemas";

/**
 * The purposes whose routes end in a signed-in user.
 */
const SIGN_IN_PURPOSES = ["login", "register"] as const;

/**
 * The outcomes only the engine raises once a user has an account.
 */
const IDENTIFYING_OUTCOMES: ReadonlySet<string> = new Set([
  "sso_authenticated",
  "user_already_exists",
]);

/**
 * A place a walk of a flow stands: a step, and whether the user is known there.
 */
type Position = {
  /**
   * The step.
   */
  readonly step: Step;

  /**
   * Whether the user was identified on the way here.
   */
  readonly identified: boolean;
};

/**
 * Finds the sign-in routes of a configuration that check no passkey.
 */
export class MfaRoutes {
  /**
   * The configuration judged.
   */
  private readonly config: ZitadelConfig;

  /**
   * Hold the configuration to judge.
   *
   * @param config - The configuration.
   */
  constructor(config: ZitadelConfig) {
    this.config = config;
  }

  /**
   * One warning per flow that has such a route, when the configuration
   * requires `mfa_enabled`.
   *
   * @returns The warnings, each naming its file and every route's step and
   *   outcome; none when MFA is not required.
   */
  get warnings(): readonly string[] {
    if (!this.config.policies.requiresMfa) {
      return [];
    }
    return this.config.flows.all.flatMap((flow) => {
      const schema = this.config.flows.findSchemaOf(flow);
      // A schema only the server holds cannot be read, so its flow is judged.
      const readable = schema !== undefined && !schema.isExternal;
      if (readable && !MfaRoutes.signsAnyoneIn(schema)) {
        return [];
      }
      const routes = MfaRoutes.routesWithoutPasskey(flow, schema?.identifier);
      if (routes.length === 0) {
        return [];
      }
      const list = new Intl.ListFormat("en", { type: "conjunction" }).format(routes);
      return [
        `${flow.path}: with mfa_enabled, a user who finishes through ${list} is refused once the policy is enforced, because no passkey is checked on the way`,
      ];
    });
  }

  /**
   * Whether the policy applies to the users of a schema.
   *
   * @param schema - The schema.
   * @returns True when it enables a sign-in method.
   */
  private static signsAnyoneIn(schema: UserSchema): boolean {
    const methods = schema.enabledMethods;
    return methods.password || methods.passkey || schema.isSsoEnabled;
  }

  /**
   * The last moves of the routes that identify a user and reach the end of a
   * flow without a passkey action.
   *
   * @param flow - The flow.
   * @param identifier - The property that identifies a user, when known.
   * @returns Each move once, as `"outcome" on step "name"`, in the order the
   *   flow writes its steps.
   */
  private static routesWithoutPasskey(
    flow: Flow,
    identifier: string | undefined,
  ): readonly string[] {
    const steps = new Map<string, Step>(
      flow.steps.map((step) => {
        return [step.name, step];
      }),
    );
    const queue: Position[] = SIGN_IN_PURPOSES.flatMap((purpose) => {
      const step = steps.get(flow.value.purposes[purpose] ?? "");
      return step === undefined ? [] : [{ step, identified: false }];
    });
    const seen = new Set<string>();
    const ending = new Set<string>();
    // The queue grows while it is read, which `for...of` follows.
    for (const position of queue) {
      const key = `${position.step.name}\n${position.identified}`;
      if (seen.has(key)) {
        continue;
      }
      seen.add(key);
      for (const transition of position.step.transitions) {
        const action = position.step.actions.find((candidate) => {
          return candidate.name === transition.outcome;
        });
        const checksPasskey = PASSKEY_ACTION_KINDS.some((kind) => {
          return kind === action?.kind;
        });
        if (checksPasskey) {
          continue;
        }
        const target = steps.get(MfaRoutes.targetOf(flow, transition) ?? "");
        if (target === undefined) {
          continue;
        }
        const identified =
          position.identified ||
          IDENTIFYING_OUTCOMES.has(transition.outcome) ||
          (action?.kind === "submit" &&
            (position.step.createsUser || MfaRoutes.collectsIdentifier(position.step, identifier)));
        if (target.isTerminal) {
          if (identified) {
            ending.add(`"${transition.outcome}" on step "${position.step.name}"`);
          }
          continue;
        }
        // A button that changes the purpose starts over, with nobody identified.
        const restarts =
          action?.kind === "navigate" && MfaRoutes.purposeOf(transition) !== undefined;
        queue.push({ step: target, identified: identified && !restarts });
      }
    }
    return flow.steps.flatMap((step) => {
      return [...ending].filter((route) => {
        return route.endsWith(` on step "${step.name}"`);
      });
    });
  }

  /**
   * Whether a step asks who is signing in.
   *
   * @param step - The step.
   * @param identifier - The property that identifies a user; when unknown,
   *   any field that is not a sign-in method counts.
   * @returns True when it does.
   */
  private static collectsIdentifier(step: Step, identifier: string | undefined): boolean {
    return step.fields.some((field) => {
      if (identifier === undefined) {
        return field !== PASSWORD_FIELD;
      }
      return field === identifier;
    });
  }

  /**
   * The purpose a transition changes to.
   *
   * @param transition - The transition.
   * @returns The purpose, or `undefined` when it names none.
   */
  private static purposeOf(transition: Transition): string | undefined {
    if (transition.kind === "step" || transition.kind === "purpose") {
      return transition.purpose;
    }
    return undefined;
  }

  /**
   * The step of this flow a transition goes to.
   *
   * @param flow - The flow.
   * @param transition - The transition.
   * @returns The step's name, or `undefined` when it leaves the flow.
   */
  private static targetOf(flow: Flow, transition: Transition): string | undefined {
    if (transition.kind === "step") {
      return transition.target;
    }
    if (transition.kind === "purpose") {
      const purposes: Readonly<Record<string, string | undefined>> = flow.value.purposes;
      return purposes[transition.purpose];
    }
    return undefined;
  }
}
