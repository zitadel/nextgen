/**
 * Asks Zitadel's decision API whether a caller may take an action, runs it
 * when allowed and reports the outcome (contracts, section 3). It throws the
 * errors of `@zitadel/sdk-resource`, so the package's MCP glue turns them
 * into answers an agent can act on.
 *
 * `@zitadel/sdk-resource`'s own `decided` throws until the Decisions lane
 * fills it in; switch to it then and delete this file.
 */
import {
  ZitadelApprovalPending,
  type ZitadelCaller,
  type ZitadelDecisionContext,
  ZitadelDenied,
} from "@zitadel/sdk-resource";

export interface DecisionsOptions {
  /** The decision API's base, such as `http://localhost:8080/api/v1`. */
  readonly apiUrl: string;
  /** The API's own client, which authenticates its decision requests. */
  readonly clientId: string;
  readonly clientSecret: string;
  /** The API's identifier: which API's rules decide. */
  readonly resource: string;
  readonly fetch?: typeof fetch;
}

export interface DecideOptions {
  /** Resume a decision that was pending. */
  readonly decisionId?: string;
  /** Opaque, recorded with the decision, such as `order:ord_42`. */
  readonly resource?: string;
}

interface Decision {
  readonly decision_id: string;
  readonly decision: "allow" | "deny" | "ask";
  readonly status?: string;
  readonly rule?: string;
  readonly reason?: string;
  readonly approval?: { readonly url: string };
}

export interface Decisions {
  decided<T>(
    caller: ZitadelCaller,
    action: string,
    context: ZitadelDecisionContext,
    run: () => Promise<T>,
    options?: DecideOptions,
  ): Promise<T>;
}

const basic = (id: string, secret: string): string =>
  `Basic ${btoa(`${encodeURIComponent(id)}:${encodeURIComponent(secret)}`)}`;

export function createDecisions(options: DecisionsOptions): Decisions {
  const doFetch = options.fetch ?? fetch;

  async function call(method: "GET" | "POST", path: string, body?: unknown): Promise<Decision> {
    const response = await doFetch(`${options.apiUrl}${path}`, {
      method,
      headers: {
        authorization: basic(options.clientId, options.clientSecret),
        ...(body === undefined ? {} : { "content-type": "application/json" }),
      },
      ...(body === undefined ? {} : { body: JSON.stringify(body) }),
    });
    if (!response.ok) {
      throw new Error(`${method} ${path} answered ${response.status}: ${await response.text()}`);
    }
    return (await response.json()) as Decision;
  }

  const report = (decisionId: string, outcome: "succeeded" | "failed", detail?: unknown) =>
    call("POST", `/decisions/${encodeURIComponent(decisionId)}/outcome`, {
      outcome,
      ...(detail === undefined ? {} : { detail }),
    });

  return {
    async decided(caller, action, context, run, decideOptions = {}) {
      const decision =
        decideOptions.decisionId === undefined
          ? await call("POST", "/decisions", {
              token: caller.token,
              api: options.resource,
              action,
              context,
              ...(decideOptions.resource ? { resource: decideOptions.resource } : {}),
            })
          : await call("GET", `/decisions/${encodeURIComponent(decideOptions.decisionId)}`);
      const allowed =
        decision.status === undefined
          ? decision.decision === "allow"
          : decision.status === "allowed";
      const pending =
        decision.status === undefined ? decision.decision === "ask" : decision.status === "pending";
      if (pending) {
        throw new ZitadelApprovalPending(decision.decision_id, decision.approval?.url ?? "");
      }
      if (!allowed) {
        throw new ZitadelDenied(
          decision.decision_id,
          decision.reason ?? decision.status,
          decision.rule,
        );
      }
      const ran = await run().then(
        (value) => ({ ok: true as const, value }),
        (error: unknown) => ({ ok: false as const, error }),
      );
      if (!ran.ok) {
        await report(decision.decision_id, "failed", {
          error: ran.error instanceof Error ? ran.error.message.slice(0, 500) : "failed",
        });
        throw ran.error;
      }
      await report(decision.decision_id, "succeeded");
      return ran.value;
    },
  };
}
