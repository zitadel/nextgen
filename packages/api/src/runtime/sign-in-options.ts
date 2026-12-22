import { CreateFlowBodyPurpose } from "../generated/model/createFlowBodyPurpose";

/**
 * The query parameters that carry the sign-in options from an app to the login page, next to `next`,
 * `flow` and `auth_request`. `signIn()` and the server guards write them, and `<zitadel-login>` reads
 * them, so both sides name them from here.
 *
 * The account name is visible in the URL, in logs and in the browser history. It carries no secret,
 * and the server never trusts it.
 */
export const SIGN_IN_PARAMS = {
  accountName: "account_name",
  flowPurpose: "flow_purpose",
  teamId: "team_id",
} as const;

/**
 * The most characters that the server accepts as an account name (`hint.login_name`).
 */
export const ACCOUNT_NAME_MAX_LENGTH: number = 254;

/**
 * The flow purposes that the server knows, the values of `purpose` when a flow starts. They come
 * from the generated contract, so a purpose the API adds is known here too.
 */
export const FLOW_PURPOSES: readonly CreateFlowBodyPurpose[] = Object.values(CreateFlowBodyPurpose);

/**
 * One of the {@link FLOW_PURPOSES}.
 */
export type FlowPurpose = CreateFlowBodyPurpose;

/**
 * The sign-in options that travel in the URL of the login page.
 *
 * @example
 * ```ts
 * const options: SignInOptions = { accountName: "ada@example.com", flowPurpose: "register" };
 * ```
 */
export interface SignInOptions {
  /**
   * The account name to pre-fill in the sign-in field.
   */
  readonly accountName?: string | undefined;

  /**
   * The purpose of the flow, which selects the screen to open.
   */
  readonly flowPurpose?: string | undefined;

  /**
   * The team to scope the sign-in to.
   */
  readonly teamId?: string | undefined;
}

/**
 * Whether `value` is a flow purpose that the server knows.
 *
 * @param value - The text to check.
 * @returns `true` for one of the {@link FLOW_PURPOSES}.
 *
 * @example
 * ```ts
 * isFlowPurpose("register"); // true
 * ```
 */
export function isFlowPurpose(value: string): value is FlowPurpose {
  return FLOW_PURPOSES.some((purpose) => {
    return purpose === value;
  });
}

/**
 * Whether `value` is short enough and holds no control or bidirectional control character. A
 * character outside the basic plane counts once.
 *
 * @param value - The text to check.
 * @param maxLength - The most characters that the text may have.
 * @returns `true` when the text is acceptable.
 *
 * @example
 * ```ts
 * isPlainText("team-1", 128); // true
 * ```
 */
function isPlainText(value: string, maxLength: number): boolean {
  return [...value].length <= maxLength && !/[\p{Cc}\p{Bidi_Control}]/u.test(value);
}

/**
 * Whether `value` can be an account name: at most {@link ACCOUNT_NAME_MAX_LENGTH} characters and no
 * control or bidirectional control character.
 *
 * The server's contract sets only the length. The rule on control characters is the SDK's own,
 * since the name comes from a link that anyone can write.
 *
 * @param value - The text to check.
 * @returns `true` when the name is acceptable.
 *
 * @example
 * ```ts
 * isAccountName("ada@example.com"); // true
 * ```
 */
export function isAccountName(value: string): boolean {
  return isPlainText(value, ACCOUNT_NAME_MAX_LENGTH);
}

/**
 * The longest team id that a sign-in option accepts, in characters.
 */
export const TEAM_ID_MAX_LENGTH: number = 128;

/**
 * Whether a value can be a team id: at most {@link TEAM_ID_MAX_LENGTH} characters and no control or bidirectional control character.
 *
 * @param value - The text to check.
 * @returns `true` when the text is acceptable.
 *
 * @example
 * ```ts
 * isTeamId("team-1"); // true
 * ```
 */
export function isTeamId(value: string): boolean {
  return isPlainText(value, TEAM_ID_MAX_LENGTH);
}

/**
 * The flow purposes that need a signed-in visitor, so a login page opened for one of them must not
 * send a signed-in visitor away.
 */
export const SIGNED_IN_FLOW_PURPOSES: readonly FlowPurpose[] = [
  "profiling",
  "reauth",
  "link_account",
];

/**
 * What is wrong with a sign-in option.
 */
export interface SignInOptionsProblem {
  /**
   * The name of the option that is not acceptable.
   */
  readonly option: keyof SignInOptions;

  /**
   * What is wrong, for an error message. It never holds the value, because an account name must not
   * reach a log through an error.
   */
  readonly message: string;
}

/**
 * The first option that is not acceptable, named for an error message. The message never holds the
 * value, because an account name must not reach a log through an error.
 *
 * @param options - The options to check. An empty or missing one is skipped.
 * @returns The first option that is not acceptable and what is wrong with it, or `undefined` when
 *   every option is acceptable.
 *
 * @example
 * ```ts
 * signInOptionsProblem({ flowPurpose: "enroll" });
 * // { option: "flowPurpose", message: "flowPurpose must be one of login, register, ..." }
 * ```
 */
export function signInOptionsProblem(options: SignInOptions): SignInOptionsProblem | undefined {
  if (options.flowPurpose && !isFlowPurpose(options.flowPurpose)) {
    return {
      option: "flowPurpose",
      message: `flowPurpose must be one of ${FLOW_PURPOSES.join(", ")}.`,
    };
  }
  if (options.accountName && !isAccountName(options.accountName)) {
    return {
      option: "accountName",
      message: `accountName must be at most ${ACCOUNT_NAME_MAX_LENGTH} characters and hold no control or bidirectional control character.`,
    };
  }
  if (options.teamId && !isTeamId(options.teamId)) {
    return {
      option: "teamId",
      message: `teamId must be at most ${TEAM_ID_MAX_LENGTH} characters and hold no control or bidirectional control character.`,
    };
  }
  return undefined;
}

/**
 * The sign-in options that a login page URL carries. A value that is not acceptable is left out, so
 * a crafted link cannot fail the page.
 *
 * @param query - The query of the login page.
 * @returns The options that are present and acceptable.
 *
 * @example
 * ```ts
 * signInOptionsFromQuery(new URLSearchParams("flow_purpose=register&team_id=t1"));
 * // { flowPurpose: "register", teamId: "t1" }
 * ```
 */
export function signInOptionsFromQuery(query: URLSearchParams): SignInOptions {
  const accountName = query.get(SIGN_IN_PARAMS.accountName);
  const flowPurpose = query.get(SIGN_IN_PARAMS.flowPurpose);
  const teamId = query.get(SIGN_IN_PARAMS.teamId);
  return {
    ...(accountName && isAccountName(accountName) ? { accountName } : {}),
    ...(flowPurpose && isFlowPurpose(flowPurpose) ? { flowPurpose } : {}),
    ...(teamId && isTeamId(teamId) ? { teamId } : {}),
  };
}
