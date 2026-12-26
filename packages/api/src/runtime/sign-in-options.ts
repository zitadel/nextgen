/**
 * The query parameters that carry the sign-in options from an app to the login page, next to `next`,
 * `sign_in` and `auth_request`. `signIn()` and the server guards write them, and `<zitadel-login>` reads
 * them, so both sides name them from here.
 *
 * The account name is visible in the URL, in logs and in the browser history. It carries no secret,
 * and the server never trusts it.
 */
export const SIGN_IN_PARAMS = {
  accountName: "account_name",
  purpose: "purpose",
} as const;

/**
 * The most characters that an account name may have, those of the longest email address.
 */
export const ACCOUNT_NAME_MAX_LENGTH: number = 254;

/**
 * What a visitor can open the login page for: to sign in, or to create an account.
 */
export const SIGN_IN_PURPOSES = ["login", "register"] as const;

/**
 * One of the {@link SIGN_IN_PURPOSES}.
 */
export type SignInPurpose = (typeof SIGN_IN_PURPOSES)[number];

/**
 * The sign-in options that travel in the URL of the login page.
 *
 * @example
 * ```ts
 * const options: SignInOptions = { accountName: "ada@example.com", purpose: "register" };
 * ```
 */
export interface SignInOptions {
  /**
   * The account name to pre-fill in the sign-in field.
   */
  readonly accountName?: string | undefined;

  /**
   * The screen to open: `login` or `register`.
   */
  readonly purpose?: string | undefined;
}

/**
 * Whether `value` is something a visitor can open the login page for.
 *
 * @param value - The text to check.
 * @returns `true` for one of the {@link SIGN_IN_PURPOSES}.
 *
 * @example
 * ```ts
 * isSignInPurpose("register"); // true
 * ```
 */
export function isSignInPurpose(value: string): value is SignInPurpose {
  return SIGN_IN_PURPOSES.some((purpose) => {
    return purpose === value;
  });
}

/**
 * Whether `value` can be an account name: at most {@link ACCOUNT_NAME_MAX_LENGTH} characters and no
 * control or bidirectional control character, since the name comes from a link that anyone can
 * write. A character outside the basic plane counts once.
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
  return [...value].length <= ACCOUNT_NAME_MAX_LENGTH && !/[\p{Cc}\p{Bidi_Control}]/u.test(value);
}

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
 * signInOptionsProblem({ purpose: "enroll" });
 * // { option: "purpose", message: "purpose must be one of login, register." }
 * ```
 */
export function signInOptionsProblem(options: SignInOptions): SignInOptionsProblem | undefined {
  if (options.purpose && !isSignInPurpose(options.purpose)) {
    return {
      option: "purpose",
      message: `purpose must be one of ${SIGN_IN_PURPOSES.join(", ")}.`,
    };
  }
  if (options.accountName && !isAccountName(options.accountName)) {
    return {
      option: "accountName",
      message: `accountName must be at most ${ACCOUNT_NAME_MAX_LENGTH} characters and hold no control or bidirectional control character.`,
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
 * signInOptionsFromQuery(new URLSearchParams("purpose=register&account_name=ada%40example.com"));
 * // { purpose: "register", accountName: "ada@example.com" }
 * ```
 */
export function signInOptionsFromQuery(query: URLSearchParams): SignInOptions {
  const accountName = query.get(SIGN_IN_PARAMS.accountName);
  const purpose = query.get(SIGN_IN_PARAMS.purpose);
  return {
    ...(accountName && isAccountName(accountName) ? { accountName } : {}),
    ...(purpose && isSignInPurpose(purpose) ? { purpose } : {}),
  };
}
