import type { ZitadelAuth } from "../auth.ts";
import { randomValue } from "../authorize/authorize.ts";
import { ZitadelSealer } from "../credential/credential.ts";
import type { ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { carriesToken } from "../proof/dpop.ts";
import type { ZitadelCallOptions } from "../port/port.ts";

const defaultSeconds = 600;
const maximumSeconds = 3600;

/**
 * Sends the user to a page of the MCP server during a tool call.
 */
export interface ZitadelUrlQuestion {
  /**
   * A path on the origin of the MCP server.
   */
  readonly path: string;
  readonly message: string;
  /**
   * How long the question stays open. Default ten minutes, at most one hour.
   */
  readonly ttlSeconds?: number | undefined;
}

/**
 * What a tool returns while the question has no answer. The second form is for
 * a client that cannot open a link itself.
 */
export type ZitadelQuestionResult =
  | {
      readonly resultType: "input_required";
      readonly inputRequests: {
        readonly url: {
          readonly method: "elicitation/create";
          readonly params: {
            readonly mode: "url";
            readonly message: string;
            readonly url: string;
            readonly elicitationId: string;
          };
        };
      };
      readonly requestState: string;
    }
  | {
      readonly content: { type: "text"; text: string }[];
      readonly isError: true;
    };

/**
 * The state of a question in one tool call.
 */
export type ZitadelUrlQuestionState =
  | { readonly answered: true }
  | { readonly answered: false; readonly result: ZitadelQuestionResult };

/**
 * A question that its own user opened.
 */
export interface ZitadelUrlAnswer {
  /**
   * Marks the question as done.
   *
   * @throws ZitadelAuthError `callback_invalid` if the question is over.
   */
  complete(options?: ZitadelCallOptions): Promise<void>;
}

/**
 * The part of the tool context of the SDK that a question needs.
 */
export interface ZitadelToolContext {
  readonly mcpReq: {
    readonly id: string | number;
    readonly envelope?: Readonly<Record<string, unknown>> | undefined;
  };
  readonly http?:
    | {
        readonly authInfo?:
          | { readonly extra?: Readonly<Record<string, unknown>> | undefined }
          | undefined;
      }
    | undefined;
}

/**
 * The call that the endpoint read from the body, by JSON-RPC ID.
 */
export interface ZitadelToolCall {
  readonly name: unknown;
  readonly arguments: unknown;
}

interface Question {
  readonly key: string;
  readonly user: string;
  readonly expires: number;
}

/**
 * JSON with sorted keys, so that the order of the arguments does not matter.
 */
function stable(value: unknown): string {
  return JSON.stringify(value, (_key, one: unknown) =>
    typeof one === "object" && one !== null && !Array.isArray(one)
      ? Object.fromEntries(Object.entries(one).sort(([a], [b]) => (a < b ? -1 : 1)))
      : one,
  );
}

function opensLinks(context: ZitadelToolContext): boolean {
  const capabilities = context.mcpReq.envelope?.["io.modelcontextprotocol/clientCapabilities"] as
    | { readonly elicitation?: { readonly url?: unknown } | undefined }
    | undefined;
  return capabilities?.elicitation?.url !== undefined;
}

/**
 * The questions of one endpoint. Answers are kept in the cache of the application,
 * so servers that share it share the answers.
 *
 * @example
 * ```ts
 * const questions = new ZitadelUrlQuestions(options);
 * ```
 */
export class ZitadelUrlQuestions {
  readonly #auth: ZitadelAuth;
  readonly #origin: string;
  readonly #consentOrigins: readonly string[];

  constructor(auth: ZitadelAuth, resourceUrl: string, consentOrigins: readonly string[] = []) {
    this.#auth = auth;
    this.#origin = new URL(resourceUrl).origin;
    if (consentOrigins.some((one) => URL.parse(one)?.origin !== one || !one.startsWith("https:"))) {
      throw new ZitadelAuthError("config_invalid", { field: "consentOrigins" });
    }
    this.#consentOrigins = [new URL(auth.config.issuer).origin, ...consentOrigins];
  }

  #sealer(): ZitadelSealer {
    const { secrets } = this.#auth.config;
    if (secrets === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    return new ZitadelSealer(secrets);
  }

  /**
   * Asks the caller of a tool to do something on a page. The question is bound
   * to the user, the tool and its arguments, so the retry of the same call
   * finds the answer. An answer counts once.
   *
   * @throws ZitadelAuthError `login_required` without a token, and `config_invalid`.
   * @example
   * ```ts
   * const question = await endpoint.askUrl(ctx, { path: "/connect", message: "Connect first." });
   * ```
   */
  async ask(
    context: ZitadelToolContext,
    question: ZitadelUrlQuestion,
  ): Promise<ZitadelUrlQuestionState> {
    const extra = context.http?.authInfo?.extra;
    const principal = extra?.principal as ZitadelPrincipal | undefined;
    const calls = extra?.calls as ReadonlyMap<unknown, ZitadelToolCall> | undefined;
    const call = calls?.get(context.mcpReq.id);
    if (principal === undefined || call === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    const { path, message, ttlSeconds = defaultSeconds } = question;
    const page = URL.parse(path, this.#origin);
    if (
      !message ||
      !(ttlSeconds > 0 && ttlSeconds <= maximumSeconds) ||
      !/^\/(?![/\\])/.test(path) ||
      path.includes("\\") ||
      page?.origin !== this.#origin
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "question" });
    }
    const sealer = this.#sealer();
    const bound = stable([
      this.#auth.issuer,
      principal.id,
      call.name,
      call.arguments ?? null,
      path,
    ]);
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(bound));
    const id = Array.from(new Uint8Array(digest), (byte) =>
      byte.toString(16).padStart(2, "0"),
    ).join("");
    const key = `zitadel:mcp:question:${id}`;
    const { cache, clock } = this.#auth.services;
    const answer = await cache.get(`${key}:answered`);
    // Only one of two retries at the same time uses the answer.
    if (
      answer !== undefined &&
      (await cache.addIfAbsent(`${key}:used:${answer}`, maximumSeconds))
    ) {
      return { answered: true };
    }
    const expires = Math.floor(clock.now().getTime() / 1000 + ttlSeconds);
    const value: Question = { key, user: principal.id, expires };
    page.searchParams.set("question", await sealer.seal("mcp-question", JSON.stringify(value)));
    const short = id.slice(0, 32);
    if (!opensLinks(context)) {
      const text = `${message}\n${page.href}\nThen try again.`;
      return { answered: false, result: { content: [{ type: "text", text }], isError: true } };
    }
    return {
      answered: false,
      result: {
        resultType: "input_required",
        inputRequests: {
          url: {
            method: "elicitation/create",
            params: { mode: "url", message, url: page.href, elicitationId: short },
          },
        },
        requestState: short,
      },
    };
  }

  /**
   * Asks the caller of a tool to give consent on the page that a `consent_required`
   * error names. The link must be `https` on the origin of the login server or on
   * a listed `consentOrigins` origin, and it is never fetched. A client without URL
   * mode gets the text without the link. Retrying the call after consent works. The
   * consent page of the login server must check that it is the same user.
   *
   * @throws ZitadelAuthError `login_required`, or `server_refused` for another link.
   * @example
   * ```ts
   * const result = await endpoint.askConsent(ctx, error);
   * ```
   */
  async consent(
    context: ZitadelToolContext,
    error: ZitadelAuthError,
  ): Promise<ZitadelQuestionResult> {
    if (error.consentUrl === undefined) {
      throw error;
    }
    const extra = context.http?.authInfo?.extra;
    const principal = extra?.principal as ZitadelPrincipal | undefined;
    const calls = extra?.calls as ReadonlyMap<unknown, ZitadelToolCall> | undefined;
    const call = calls?.get(context.mcpReq.id);
    if (principal === undefined || call === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    const link = URL.parse(error.consentUrl);
    if (
      link?.protocol !== "https:" ||
      link.username !== "" ||
      link.password !== "" ||
      !this.#consentOrigins.includes(link.origin)
    ) {
      throw new ZitadelAuthError("server_refused", {});
    }
    if (!opensLinks(context)) {
      const text = "Give consent in your browser, then try again.";
      return { content: [{ type: "text", text }], isError: true };
    }
    const bound = stable([
      this.#auth.issuer,
      principal.id,
      call.name,
      call.arguments ?? null,
      link.href,
    ]);
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(bound));
    const short = Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0"))
      .join("")
      .slice(0, 32);
    return {
      resultType: "input_required",
      inputRequests: {
        url: {
          method: "elicitation/create",
          params: {
            mode: "url",
            message: "Give consent to continue, then try again.",
            url: link.href,
            elicitationId: short,
          },
        },
      },
      requestState: short,
    };
  }

  /**
   * Reads the question of a page request. The request must carry the web
   * session of the user who was asked.
   *
   * @throws ZitadelAuthError `callback_invalid`, `login_required` or `permission_missing`.
   * @example
   * ```ts
   * const answer = await endpoint.urlAnswer(request);
   * await answer.complete();
   * ```
   */
  async answer(request: Request, options?: ZitadelCallOptions): Promise<ZitadelUrlAnswer> {
    const invalid = () => new ZitadelAuthError("callback_invalid", {});
    const sealed = new URL(request.url).searchParams.get("question");
    const plain = sealed ? await this.#sealer().open("mcp-question", sealed) : undefined;
    if (plain === undefined) {
      throw invalid();
    }
    const question = JSON.parse(plain) as Question;
    const { cache, clock } = this.#auth.services;
    const left = () => Math.ceil(question.expires - clock.now().getTime() / 1000);
    if (left() <= 0) {
      throw invalid();
    }
    const session = carriesToken(request)
      ? undefined
      : await this.#auth.sessions.load(request, options);
    if (session === undefined) {
      throw new ZitadelAuthError("login_required", { loginUrl: undefined });
    }
    if (session.userId !== question.user) {
      throw new ZitadelAuthError("permission_missing", {});
    }
    return {
      complete: async (call) => {
        if (left() <= 0) {
          throw invalid();
        }
        await cache.put(
          `${question.key}:answered`,
          randomValue(this.#auth.services.random),
          left(),
          call,
        );
      },
    };
  }
}
