import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

/**
 * The wire shape of a flow response, as far as the outcome checks read it.
 * Kept loose on purpose: the checks branch only on what the server renders.
 */
export interface FlowField {
  name: string;
  type: string;
  required?: boolean;
  value?: unknown;
  read_only?: boolean;
  /**
   * The autofill tokens the server puts on the field. On a password field,
   * `current-password` means the value is checked against the one the person
   * has, and `new-password` that it becomes theirs.
   */
  autocomplete?: string;
  validation?: {
    format?: string;
    min_length?: number;
    max_length?: number;
    enum?: unknown[];
    const?: unknown;
  };
}

export interface FlowAction {
  name: string;
  kind: string;
  primary?: boolean;
}

export interface FlowStep {
  name: string;
  purpose?: string;
  error?: string | null;
  notice?: string | null;
  complete?: string;
  redirect_url?: string;
  fields: FlowField[];
  actions: FlowAction[];
  gates: Record<string, { kind: string; provider: string; challenge?: PowChallenge }>;
  sso_providers?: { id: string; name: string }[];
  challenge?: { challenge_id: string; method: string; options: Record<string, unknown> };
}

export interface PowChallenge {
  protocol: string;
  challenge_id: string;
  profile_id: string;
  salt: string;
  nonce: string;
  key_prefix: string;
  expires_at: string;
}

export interface FlowResponse {
  id: string;
  step: FlowStep;
  handoff_token?: string;
}

export interface SubmitInput {
  action: string;
  fields?: Record<string, unknown>;
  gate_proofs?: Record<string, string>;
  challenge_response?: { challenge_id: string; method: string; proof: unknown };
  sso_provider_id?: string;
  return_target?: string;
}

export interface DriverTarget {
  baseUrl: string;
  projectId: string;
  projectSecret: string;
  /** The app origin a browser would send; it must be on the project's allowlist. */
  origin: string;
  /** Stops every request when the run is cancelled. */
  signal?: AbortSignal;
}

/**
 * Drives one flow over the Flow API the way `<zitadel-login>` does, minus the
 * rendering: a one-cookie jar keeps the sealed `_zflow_` cookie, plus the SSO
 * binding cookie a provider sign-in sets.
 */
export class FlowDriver {
  private readonly flowCookies = new Map<string, string>();
  private readonly cookies = new Map<string, string>();
  flowId = "";

  readonly target: DriverTarget;

  constructor(target: DriverTarget) {
    this.target = target;
  }

  private flows(): string {
    return `/projects/${encodeURIComponent(this.target.projectId)}/flows`;
  }

  async start(purpose: "login" | "register"): Promise<FlowResponse> {
    const response = await this.call("POST", this.flows(), { purpose });
    this.flowId = response.id;
    return response;
  }

  async current(): Promise<FlowResponse> {
    return this.call("GET", `${this.flows()}/${encodeURIComponent(this.flowId)}`);
  }

  async submit(input: SubmitInput): Promise<FlowResponse> {
    const response = await this.call(
      "POST",
      `${this.flows()}/${encodeURIComponent(this.flowId)}/submit`,
      input as unknown as Record<string, unknown>,
    );
    this.flowId = response.id;
    return response;
  }

  /** Cookies for a request the driver does not make itself, such as an SSO callback. */
  cookieHeader(): string {
    return [...this.cookies.entries()].map(([name, value]) => `${name}=${value}`).join("; ");
  }

  absorb(response: Response): void {
    for (const raw of response.headers.getSetCookie()) {
      const [pair] = raw.split(";", 1);
      if (!pair) continue;
      const eq = pair.indexOf("=");
      const name = pair.slice(0, eq);
      const value = pair.slice(eq + 1);
      if (name.startsWith("_zflow_")) {
        if (value) {
          this.flowCookies.clear();
          this.flowCookies.set(name, value);
        } else {
          this.flowCookies.delete(name);
        }
        continue;
      }
      if (value) this.cookies.set(name, value);
      else this.cookies.delete(name);
    }
  }

  private flowCookieHeader(): string {
    return [...this.flowCookies.entries()].map(([name, value]) => `${name}=${value}`).join("; ");
  }

  private async call(
    method: "GET" | "POST",
    path: string,
    body?: Record<string, unknown>,
  ): Promise<FlowResponse> {
    const cookie = [this.flowCookieHeader(), this.cookieHeader()].filter(Boolean).join("; ");
    const response = await fetch(`${apiBaseUrl(this.target.baseUrl)}${path}`, {
      method,
      headers: {
        "content-type": "application/json",
        authorization: `Bearer ${this.target.projectSecret}`,
        origin: this.target.origin,
        ...(cookie ? { cookie } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
      signal: this.target.signal,
    });
    this.absorb(response);
    const parsed = (await response.json().catch(() => undefined)) as
      | (FlowResponse & { message?: string; code?: string })
      | undefined;
    // A refused submit re-renders the step with its error: that is an outcome
    // the walker reads, not a transport failure.
    if (!response.ok && response.status < 500 && parsed?.step) {
      return parsed;
    }
    if (!response.ok || !parsed) {
      throw new FlowCallError(method, path, response.status, parsed);
    }
    return parsed;
  }
}

export class FlowCallError extends Error {
  readonly status: number;
  /** What the server said, without the call it answered. */
  readonly detail: string;

  constructor(method: string, path: string, status: number, body: unknown) {
    const detail =
      body && typeof body === "object"
        ? ((body as { message?: string; code?: string }).message ??
          (body as { code?: string }).code ??
          JSON.stringify(body))
        : "no body";
    // The ids are the throwaway project's: noise in a report, and different on every run.
    const route = path.replace(/proj_[A-Z0-9]+/, "{project}").replace(/flow_[A-Z0-9]+/, "{flow}");
    super(`${method} ${route} answered ${status}: ${detail}`);
    this.status = status;
    this.detail = detail;
  }
}
