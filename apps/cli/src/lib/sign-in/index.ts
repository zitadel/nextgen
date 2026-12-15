import { SignInError } from "./errors";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { cliClientId, discoverAuthorization, type ServerAuthorization } from "./discovery";
import { listenForCallback } from "./loopback";
import { codeChallenge, newCodeVerifier, newState } from "./pkce";
import { SignInStore, signInsPath, STALE_LOCK_MS, type StoredSignIn } from "./store";
import { revokeRefreshToken, subjectOf, tokenRequest, type TokenResponse } from "./tokens";

export { cliClientId } from "./discovery";
export { SignInError, type SignInErrorOptions, type SignInReason } from "./errors";
export type { StoredSignIn } from "./store";

/** The scope that gives a grant its refresh token. */
const OFFLINE_ACCESS = "offline_access";

/** How long before its expiry a stored access token is refreshed anyway. */
const EXPIRY_MARGIN_MS = 30_000;

/** What a run gives a sign-in: where it keeps state, and its Ctrl-C. */
export type SignInRun = Readonly<{ env: NodeJS.ProcessEnv; signal: AbortSignal }>;

/**
 * A person's sign-in at one server (`zitadel login`): the authorization code
 * flow with PKCE and a loopback redirect, as a native app signs in (RFC 8252),
 * so the browser does the signing in through the server's own login and the
 * CLI never sees a password. The tokens are kept per server in the CLI's
 * config directory, refreshed as they expire, and forgotten on
 * `zitadel logout`.
 *
 * ```ts
 * const token = await SignIn.at(server, run).accessToken();
 * ```
 */
export class SignIn {
  private readonly server: string;
  private readonly store: SignInStore;
  private readonly signal: AbortSignal;

  private constructor(server: string, store: SignInStore, signal: AbortSignal) {
    this.server = server;
    this.store = store;
    this.signal = signal;
  }

  /**
   * The sign-in at `server` for this run.
   *
   * @param server - The server's URL.
   * @param run - The run's environment and signal.
   * @returns The sign-in.
   * @throws {SignInError} When the machine has no config directory to keep a sign-in in.
   */
  static at(server: string, run: SignInRun): SignIn {
    const dir = telemetryConfigDir(run.env);
    if (dir === undefined) {
      throw new SignInError("There is no config directory to keep the sign-in in", {
        code: "E_VALIDATION",
        reason: "sign-in-no-config-dir",
      });
    }
    return new SignIn(server, new SignInStore(signInsPath(dir)), run.signal);
  }

  /**
   * The sign-in at `server` for this run, where one can be kept: a machine
   * with no config directory has nobody signed in, which a command that only
   * looks for a sign-in takes as that rather than as an error.
   *
   * @param server - The server's URL.
   * @param run - The run's environment and signal.
   * @returns The sign-in, or undefined when the machine has no config directory.
   */
  static findAt(server: string, run: SignInRun): SignIn | undefined {
    return telemetryConfigDir(run.env) === undefined ? undefined : SignIn.at(server, run);
  }

  /**
   * Where the sign-ins are kept.
   *
   * @returns The file's path.
   */
  get location(): string {
    return this.store.location;
  }

  /**
   * Signs the person in, and keeps the sign-in in place of any earlier one.
   * The person is asked to consent to the scopes on the server's own page,
   * where the reads start ticked and every change waits for their tick.
   *
   * @param present - Hands the authorization URL to the person: opens a browser, prints it.
   * @param timeoutMs - How long to wait for the browser.
   * @returns The stored sign-in.
   * @throws {SignInError} When the browser step fails, times out, or answers from another issuer.
   */
  async start(
    present: (authorizationUrl: string) => Promise<void>,
    timeoutMs: number,
  ): Promise<StoredSignIn> {
    const authorization = await discoverAuthorization(this.server, this.signal);
    const verifier = newCodeVerifier();
    const state = newState();
    const clientId = cliClientId(authorization.issuer);
    const loopback = await listenForCallback(state);
    try {
      const url = new URL(authorization.authorizationEndpoint);
      url.search = new URLSearchParams({
        client_id: clientId,
        redirect_uri: loopback.redirectUri,
        response_type: "code",
        scope: [...authorization.scopes, OFFLINE_ACCESS].join(" "),
        code_challenge: codeChallenge(verifier),
        code_challenge_method: "S256",
        state,
        resource: authorization.resource,
      }).toString();
      await present(url.toString());
      const callback = await waitFor(loopback.callback, timeoutMs, this.signal);
      // RFC 9207 §2.4: an answer from another issuer, or one without `iss` from
      // a server whose metadata promises it, may be a mix-up, so nothing in it
      // is used, an error's description included.
      if (
        callback.iss === undefined
          ? authorization.issParameterSupported
          : callback.iss !== authorization.issuer
      ) {
        throw new SignInError(
          `Sign-in answered without naming ${authorization.issuer} as its issuer`,
          { code: "E_AUTH", reason: "sign-in-issuer-mismatch" },
        );
      }
      if (!callback.ok) {
        throw new SignInError(`Sign-in failed: ${callback.description ?? callback.error}`, {
          code: "E_AUTH",
          reason: "sign-in-authorization-failed",
          details: { error: callback.error },
        });
      }
      const answer = await tokenRequest(
        authorization.tokenEndpoint,
        {
          grant_type: "authorization_code",
          code: callback.code,
          redirect_uri: loopback.redirectUri,
          code_verifier: verifier,
          client_id: clientId,
          resource: authorization.resource,
        },
        this.signal,
      );
      if (!answer.ok) {
        throw new SignInError(`Sign-in failed: ${answer.description ?? answer.error}`, {
          code: "E_AUTH",
          reason: "sign-in-token-exchange-failed",
          details: { error: answer.error },
        });
      }
      const signIn = stored(authorization, clientId, answer.tokens, new Date());
      await this.store.write(this.server, signIn);
      return signIn;
    } finally {
      loopback.close();
    }
  }

  /**
   * The sign-in kept for the server, as it was stored.
   *
   * @returns The sign-in, or undefined when nobody signed in there.
   */
  stored(): Promise<StoredSignIn | undefined> {
    return this.store.read(this.server);
  }

  /**
   * The person's access token: the stored one while it lives, else a fresh
   * one from the refresh token, which rotates and is stored again. Runs refresh
   * one at a time, and one that waited uses the token the run before it
   * stored. A refresh token the server no longer honours forgets the sign-in.
   *
   * @returns The token, or undefined when nobody signed in at the server.
   * @throws {SignInError} When the sign-in ended and the person must sign in again.
   */
  async accessToken(): Promise<string | undefined> {
    const current = await this.stored();
    if (current === undefined || live(current, new Date())) {
      return current?.access_token;
    }
    const deadline = AbortSignal.any([this.signal, AbortSignal.timeout(STALE_LOCK_MS)]);
    return this.store.alone(async () => {
      const latest = await this.stored();
      if (latest === undefined || live(latest, new Date())) {
        return latest?.access_token;
      }
      return (await this.refresh(latest, deadline)).access_token;
    }, deadline);
  }

  /**
   * Forgets the sign-in, and revokes its refresh token at the server, which
   * ends its grant there. The revocation is best effort: the sign-in is
   * forgotten either way.
   *
   * @returns What was forgotten, and whether the server confirmed the revocation.
   */
  async forget(): Promise<{ removed: StoredSignIn | undefined; revoked: boolean }> {
    const removed = await this.store.remove(this.server);
    if (removed?.refresh_token === undefined || removed.revocation_endpoint === undefined) {
      return { removed, revoked: false };
    }
    const revoked = await revokeRefreshToken(
      removed.revocation_endpoint,
      removed.client_id,
      removed.refresh_token,
      this.signal,
    );
    return { removed, revoked };
  }

  private async refresh(current: StoredSignIn, signal: AbortSignal): Promise<StoredSignIn> {
    const ended = new SignInError(`Your sign-in at ${this.server} ended`, {
      code: "E_AUTH",
      reason: "sign-in-ended",
    });
    if (current.refresh_token === undefined) {
      throw ended;
    }
    const answer = await tokenRequest(
      current.token_endpoint,
      {
        grant_type: "refresh_token",
        refresh_token: current.refresh_token,
        client_id: current.client_id,
        resource: current.resource,
      },
      signal,
    );
    if (!answer.ok) {
      if (answer.error === "invalid_grant") {
        await this.store.remove(this.server);
        throw ended;
      }
      throw new SignInError(
        `Refreshing your sign-in failed: ${answer.description ?? answer.error}`,
        {
          code: "E_AUTH",
          reason: "sign-in-refresh-failed",
        },
      );
    }
    const refreshed: StoredSignIn = {
      ...current,
      access_token: answer.tokens.access_token,
      access_token_expires_at: expiresAt(answer.tokens, new Date()),
      ...(answer.tokens.refresh_token === undefined
        ? {}
        : { refresh_token: answer.tokens.refresh_token }),
    };
    await this.store.write(this.server, refreshed);
    return refreshed;
  }
}

/**
 * Waits for the browser, until the run stops or `timeoutMs` passes.
 *
 * @param callback - What the loopback settles with.
 * @param timeoutMs - How long to wait.
 * @param signal - The run's signal.
 * @returns The callback.
 * @throws {SignInError} When the wait timed out.
 */
async function waitFor<T>(
  callback: Promise<T>,
  timeoutMs: number,
  signal: AbortSignal,
): Promise<T> {
  const stop = AbortSignal.any([signal, AbortSignal.timeout(timeoutMs)]);
  const stopped = new Promise<never>((_, reject) => {
    stop.addEventListener("abort", () => {
      reject(
        signal.aborted
          ? signal.reason
          : new SignInError("Nobody signed in at the browser in time", {
              code: "E_AUTH",
              reason: "sign-in-timed-out",
            }),
      );
    });
  });
  return Promise.race([callback, stopped]);
}

/** Whether a stored access token still has a while to live. */
function live(signIn: StoredSignIn, now: Date): boolean {
  return Date.parse(signIn.access_token_expires_at) - EXPIRY_MARGIN_MS > now.getTime();
}

/** When an answered access token expires, by its `expires_in`; five minutes when it says none. */
function expiresAt(tokens: TokenResponse, now: Date): string {
  return new Date(now.getTime() + (tokens.expires_in ?? 300) * 1000).toISOString();
}

/** The sign-in a token answer makes. */
function stored(
  authorization: ServerAuthorization,
  clientId: string,
  tokens: TokenResponse,
  now: Date,
): StoredSignIn {
  return {
    issuer: authorization.issuer,
    client_id: clientId,
    resource: authorization.resource,
    token_endpoint: authorization.tokenEndpoint,
    ...(authorization.revocationEndpoint === undefined
      ? {}
      : { revocation_endpoint: authorization.revocationEndpoint }),
    access_token: tokens.access_token,
    access_token_expires_at: expiresAt(tokens, now),
    ...(tokens.refresh_token === undefined ? {} : { refresh_token: tokens.refresh_token }),
    scopes: tokens.scope === undefined ? [] : tokens.scope.split(" ").filter(Boolean),
    user_id: subjectOf(tokens.access_token) ?? "",
    signed_in_at: now.toISOString(),
  };
}
