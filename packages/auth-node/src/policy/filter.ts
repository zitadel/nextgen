import type { ZitadelCoazEvaluator } from "../authzen/authzen.ts";
import type { ZitadelPrincipal } from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { warn } from "../auth.ts";
import { coazError, coazKey, type questionsOf } from "./coaz.ts";
import type { ZitadelMcpAuthInfo } from "./endpoint.ts";
import { type Listing, listings, type Message, record } from "./message.ts";
import { accessKey, parsePolicy } from "./policy.ts";

// The most pages of one list that the endpoint reads.
export const maxPages: number = 100;

export interface Entry {
  readonly match: (name: string) => boolean;
  readonly meta: unknown;
  // The address of a single resource.
  readonly address?: string | undefined;
  // The arguments that a tool or a prompt declares.
  readonly names: readonly string[];
}

// The session of a request whose caller owns it.
export interface Context {
  readonly session: string;
  readonly version: string | null;
}

// What an answer is read for.
export interface Asked {
  readonly listing: Listing | undefined;
  readonly principal: ZitadelPrincipal | undefined;
  readonly listAs: ZitadelMcpAuthInfo | undefined;
  readonly context: Context | undefined;
  readonly id: unknown;
  readonly signal: AbortSignal;
}

export interface Rules {
  readonly tools: Entry[];
  readonly prompts: Entry[];
  readonly resources: Entry[];
}

/**
 * What the filter needs of its endpoint.
 */
export interface ListSource {
  readonly coaz: ZitadelCoazEvaluator | undefined;
  readonly visibleToEveryone: boolean | undefined;
  /**
   * Forgets the rules, because the server says that its lists changed.
   */
  changed(): void;
  load(as: ZitadelMcpAuthInfo | undefined, context: Context | undefined): Promise<Rules>;
  call(
    method: string,
    params: Message,
    as: ZitadelMcpAuthInfo | undefined,
    context: Context | undefined,
  ): Promise<Message>;
  mayCall(meta: unknown, principal: ZitadelPrincipal | undefined, list: keyof Rules): boolean;
  questionsOf(
    principal: ZitadelPrincipal,
    message: Message,
    mappings: readonly unknown[],
  ): ReturnType<typeof questionsOf>;
}

/**
 * Cuts the lists in the answers of a server down to what the caller can use.
 *
 * @example
 * ```ts
 * const response = await new ListFilter(source).filtered(answer, asked);
 * ```
 */
export class ListFilter {
  readonly #endpoint: ListSource;

  constructor(endpoint: ListSource) {
    this.#endpoint = endpoint;
  }

  /**
   * The answer of the server with every list in it cut down to what the caller
   * can use. Lists are found by their form, not by the method of the request,
   * because a replayed stream or a repeated id brings them to other requests.
   */
  async filtered(response: Response, asked: Asked): Promise<Response> {
    if (!response.ok || response.body === null) {
      return response;
    }
    const type = response.headers.get("content-type")?.split(";")[0]?.trim().toLowerCase();
    const headers = new Headers(response.headers);
    headers.delete("content-length");
    const init = { status: response.status, headers };
    if (type === "text/event-stream") {
      return new Response(response.body.pipeThrough(this.#events(asked)), init);
    }
    if (type !== "application/json") {
      if (asked.listing === undefined) {
        return response;
      }
      await response.body.cancel();
      return coazError(asked.id, -32603);
    }
    const text = await response.text();
    return new Response((await this.#message(text, asked, text)) ?? text, init);
  }

  /**
   * Filters a stream event by event, so that one that stays open still flows.
   */
  #events(asked: Asked): TransformStream<Uint8Array, Uint8Array> {
    const decoder = new TextDecoder();
    const encoder = new TextEncoder();
    let buffer = "";
    const event = async (text: string): Promise<string> => {
      const lines = text.split("\n");
      const isData = (line: string) => line === "data" || line.startsWith("data:");
      const data = lines
        .filter(isData)
        .map((line) => line.slice(5).replace(/^ /, ""))
        .join("\n");
      if (data.trim() === "") {
        return text;
      }
      const out = await this.#message(data, asked, undefined);
      if (out === data) {
        return text;
      }
      const kept = lines.filter((line) => !isData(line));
      return [...kept, ...(out === undefined ? [] : [`data: ${out}`])].join("\n");
    };
    return new TransformStream({
      transform: async (chunk, controller) => {
        buffer += decoder.decode(chunk, { stream: true });
        // A line end of two characters can be cut between two chunks.
        const held = buffer.endsWith("\r") ? "\r" : "";
        const parts = buffer
          .slice(0, buffer.length - held.length)
          .replace(/\r\n?/g, "\n")
          .split("\n\n");
        buffer = `${parts.pop() ?? ""}${held}`;
        for (const part of parts) {
          controller.enqueue(encoder.encode(`${await event(part)}\n\n`));
        }
      },
      flush: async (controller) => {
        if (buffer !== "") {
          controller.enqueue(encoder.encode(await event(buffer.replace(/\r\n?/g, "\n"))));
        }
      },
    });
  }

  /**
   * One message of an answer. A text that cannot be read gives `unreadable`,
   * but never as the answer to a list.
   */
  async #message(
    json: string,
    asked: Asked,
    unreadable: string | undefined,
  ): Promise<string | undefined> {
    const { listing, principal } = asked;
    let id = asked.id;
    try {
      let parsed: unknown;
      try {
        parsed = JSON.parse(json);
      } catch (error) {
        if (listing === undefined) {
          return unreadable;
        }
        throw error;
      }
      if (Array.isArray(parsed)) {
        throw new ZitadelAuthError("server_unavailable", {});
      }
      const message = record(parsed);
      if (/^notifications\/(tools|prompts|resources)\/list_changed$/.test(String(message.method))) {
        this.#endpoint.changed();
      }
      if (
        message.result === undefined &&
        (typeof message.method === "string" || message.error !== undefined)
      ) {
        return json;
      }
      id = message.id ?? id;
      const result = record(message.result);
      if (listing !== undefined && !Array.isArray(result[listing[0]])) {
        throw new ZitadelAuthError("server_unavailable", {});
      }
      const found = Object.entries(listings).filter(([, [field]]) => Array.isArray(result[field]));
      if (found.length === 0) {
        return json;
      }
      const out: Record<string, unknown> = { ...result };
      // A cursor can name an entry that the caller must not learn of.
      delete out.nextCursor;
      // The list differs per caller, so a shared cache must not keep it.
      if (result.cacheScope !== undefined) {
        out.cacheScope = "private";
      }
      for (const [listMethod, [field, list, key, method]] of found) {
        // A resource is also under the rules of the templates that match it.
        const rules =
          field === "resources"
            ? await this.#endpoint.load(asked.listAs, asked.context)
            : undefined;
        const items = [...(result[field] as unknown[])];
        // One cursor cannot belong to two lists.
        if (found.length === 1) {
          items.push(...(await this.#rest(listMethod, asked, field, result.nextCursor)));
        }
        const kept: unknown[] = [];
        for (const item of items) {
          const { _meta, [key]: name } = record(item);
          const metas =
            rules === undefined
              ? [_meta]
              : rules[list].filter((entry) => entry.match(String(name))).map((entry) => entry.meta);
          if (
            this.#isForEveryone(metas) ||
            (metas.length > 0 &&
              metas.every(
                (meta) =>
                  this.#endpoint.mayCall(meta, principal, list) ||
                  this.#isUnguarded(meta, principal),
              ) &&
              (principal === undefined ||
                method === undefined ||
                (await this.#allows(principal, method, String(name), metas, asked.signal))))
          ) {
            kept.push(item);
          }
        }
        out[field] = kept;
      }
      return JSON.stringify({ ...message, result: out });
    } catch (error) {
      warn(error);
      return coazError(id, -32603).text();
    }
  }

  /**
   * The entries of the pages after the first one, so that no cursor is needed.
   */
  async #rest(method: string, asked: Asked, field: string, first: unknown): Promise<unknown[]> {
    const items: unknown[] = [];
    let cursor = first;
    for (let page = 0; cursor !== undefined && cursor !== null; page++) {
      if (page === maxPages) {
        throw new ZitadelAuthError("server_unavailable", {});
      }
      const result = await this.#endpoint.call(method, { cursor }, asked.listAs, asked.context);
      if (!Array.isArray(result[field])) {
        throw new ZitadelAuthError("server_unavailable", {});
      }
      items.push(...(result[field] as unknown[]));
      cursor = result.nextCursor;
    }
    return items;
  }

  /**
   * Whether the decision point allows the call of a listed entry. A mapping
   * that reads arguments has no answer before the call, so the entry stays.
   *
   * @throws if the decision point gives no answer.
   */
  async #allows(
    principal: ZitadelPrincipal,
    method: string,
    name: string,
    metas: readonly unknown[],
    signal: AbortSignal,
  ): Promise<boolean> {
    const { coaz } = this.#endpoint;
    const mappings = metas.map((meta) => record(meta)[coazKey]).filter((one) => one !== undefined);
    if (coaz === undefined || JSON.stringify(mappings).includes("params.arguments")) {
      return true;
    }
    let questions: ReturnType<typeof questionsOf>;
    try {
      const params = method === "resources/read" ? { uri: name } : { name };
      questions = this.#endpoint.questionsOf(principal, { method, params }, mappings);
    } catch (error) {
      if (!ZitadelAuthError.is(error, "config_invalid")) {
        throw error;
      }
      return false;
    }
    if (questions === undefined) {
      return false;
    }
    const answers = await coaz.evaluate(questions, { signal });
    return answers.length === questions.length && answers.every((one) => one.allowed);
  }

  /**
   * Whether the entry is listed also for a caller who cannot use it: every rule
   * that matches it says so, or leaves it to a endpoint that does. A rule that is
   * broken, or that nothing can check, hides it.
   */
  #isForEveryone(metas: readonly unknown[]): boolean {
    const everyone = this.#endpoint.visibleToEveryone ?? false;
    if (
      this.#endpoint.coaz === undefined &&
      metas.some((meta) => record(meta)[coazKey] !== undefined)
    ) {
      return false;
    }
    try {
      const rules = metas.flatMap((meta) => {
        const value = record(meta)[accessKey];
        return value === undefined ? [] : [parsePolicy(value)];
      });
      return rules.length === 0
        ? everyone
        : rules.every((access) => access.visibleToEveryone ?? everyone);
    } catch {
      return false;
    }
  }

  /**
   * A caller without a token also sees an entry that has no rule and no
   * mapping. A call of it still needs a token.
   */
  #isUnguarded(meta: unknown, principal: ZitadelPrincipal | undefined): boolean {
    const { [coazKey]: mapping, [accessKey]: value } = record(meta);
    return principal === undefined && mapping === undefined && value === undefined;
  }
}
