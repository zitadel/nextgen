/**
 * What the live server can do yet. Each lane (the MVP's, then the on-ramp's)
 * lands a capability; a
 * journey or a check that needs one the server lacks is **pending**, with the
 * reason the probe saw, never skipped in silence and never failed.
 *
 * Probes ask the server itself: a tool in the MCP list, a route that exists,
 * or a document `applyLoginConfig` accepts on a throwaway probe project.
 */
import {
  PASSWORD_RESET_FLOW,
  SHOP_CLIENTS,
  SHOP_MODEL,
  shopApplication,
} from "./shop-application.ts";
import type { Zitadel } from "./zitadel.ts";

export interface Capability {
  readonly name: string;
  readonly lane: string;
  readonly what: string;
}

export interface ProbeResult extends Capability {
  readonly present: boolean;
  readonly evidence: string;
}

type Probe = (
  zitadel: Zitadel,
  probe: ProbeProject,
) => Promise<{ present: boolean; evidence: string }>;

interface ProbeProject {
  readonly id: string;
  readonly secret: string;
  readonly tools: ReadonlySet<string>;
}

const tool =
  (name: string): Probe =>
  async (_, project) => ({
    present: project.tools.has(name),
    evidence: project.tools.has(name) ? `MCP lists ${name}` : `MCP does not list ${name}`,
  });

/** A route exists when it answers anything but 404 (and 405 for the wrong method) to an unauthenticated call. */
const route =
  (method: string, path: string): Probe =>
  async (zitadel) => {
    const status = await zitadel.status(method, path);
    return { present: status !== 404, evidence: `${method} ${path} answered ${status}` };
  };

/** The server accepts an application document: the shape a lane adds is live. */
const accepts =
  (parts: Parameters<typeof shopApplication>[1], set: Record<string, unknown> = {}): Probe =>
  async (zitadel, project) => {
    const config = await zitadel.call(project.secret, "getLoginConfig", {});
    const version = (config.json as { version?: string }).version;
    const applied = await zitadel.call(project.secret, "applyLoginConfig", {
      body: {
        ...(version ? { expected_version: version } : {}),
        message: "capability probe",
        set: { ...set, applications: [shopApplication("http://localhost:3003", parts)] },
      },
    });
    const fields = JSON.stringify(applied.json ?? {}).match(/"(?:set\.[^"]+|\/[^"]+)"/g) ?? [];
    return {
      present: applied.ok,
      evidence: applied.ok
        ? "applyLoginConfig accepted it"
        : `applyLoginConfig refused ${fields.length > 0 ? fields.slice(0, 4).join(", ") : applied.text.slice(0, 200)}`,
    };
  };

/**
 * An unclaimed project may not add an origin that is not loopback: the server
 * answers 403 `claim.required` with the claim link (on-ramp.md §1). A server
 * without the rule adds it, which is harmless on the probe project.
 */
const claimRequired: Probe = async (zitadel, project) => {
  const added = await zitadel.call(project.secret, "addProjectOrigin", {
    project_id: project.id,
    body: { pattern: "https://shop-probe.example.com", kind: "primary" },
  });
  const present = !added.ok && added.text.includes("claim.required");
  return {
    present,
    evidence: present
      ? "addProjectOrigin answered claim.required"
      : `addProjectOrigin answered ${added.ok ? "ok" : added.text.slice(0, 200)}`,
  };
};

const DEFINITIONS: ReadonlyArray<Capability & { readonly probe: Probe }> = [
  {
    name: "apis",
    lane: "Attach",
    what: "an application declares the APIs and MCP servers it serves (§1)",
    probe: accepts({ apis: true, agentClients: false, actions: false }),
  },
  {
    name: "agent-clients",
    lane: "Delegation",
    what: "an application client with the client_credentials and token-exchange grant types (§2), without any API",
    probe: accepts({ apis: false, agentClients: true, actions: false }),
  },
  {
    name: "actions",
    lane: "Decisions",
    what: "an API declares actions with rules, apis[].actions (§3)",
    probe: accepts({ apis: true, agentClients: false, actions: true }),
  },
  {
    name: "decisions",
    lane: "Decisions",
    what: "POST /decisions (§3)",
    probe: route("POST", "/api/v1/decisions"),
  },
  {
    name: "approvals",
    lane: "Decisions",
    what: "GET /approvals/{id} (§4)",
    probe: route("GET", "/api/v1/approvals/apv_probe"),
  },
  {
    name: "delegations",
    lane: "Delegation",
    what: "listDelegations (§2)",
    probe: tool("listDelegations"),
  },
  {
    name: "revoke-delegation",
    lane: "Delegation",
    what: "revokeDelegation (§2)",
    probe: tool("revokeDelegation"),
  },
  {
    name: "team-connections",
    lane: "Enterprise",
    what: "setTeamConnection (§10)",
    probe: tool("setTeamConnection"),
  },
  {
    name: "operate",
    lane: "Operate",
    what: "destinations and undo that ends sessions (§6, §7); probed by createDestination",
    probe: tool("createDestination"),
  },
  {
    name: "claim-required",
    lane: "Claim",
    what: "an unclaimed project adds no origin but loopback, and answers claim.required (on-ramp §1)",
    probe: claimRequired,
  },
  {
    name: "vouch",
    lane: "Vouch",
    what: "an application lets its confidential clients vouch for their users, vouch in the application (on-ramp §2)",
    probe: accepts({ apis: true, agentClients: false, actions: false, vouch: true }),
  },
  {
    name: "import-users",
    lane: "Import",
    what: "importUsers (on-ramp §3)",
    probe: tool("importUsers"),
  },
  {
    name: "dev-inbox",
    lane: "Email",
    what: "listDevMessages, the dev inbox (on-ramp §4)",
    probe: tool("listDevMessages"),
  },
  {
    name: "email-reset",
    lane: "Email",
    what: "a recovery flow resets a forgotten password with an email code (on-ramp §4)",
    probe: accepts(
      { apis: true, agentClients: false, actions: false },
      { flow_definitions: [PASSWORD_RESET_FLOW] },
    ),
  },
  {
    name: "relations",
    lane: "Authorization",
    what: "writeRelations, the project's own authorization model (on-ramp §5)",
    probe: tool("writeRelations"),
  },
  {
    name: "allowed-in-rules",
    lane: "Authorization",
    what: 'a decision rule asks the model with allowed("can_refund", "order:" + context.order_id) (on-ramp §5)',
    probe: accepts(
      { apis: true, agentClients: false, actions: true, storeRefunds: true },
      { authorization: { model: SHOP_MODEL } },
    ),
  },
  {
    name: "claim-automation",
    lane: "Shop and harness",
    what: "the harness claims a project as a person with a passkey (on-ramp §1)",
    probe: async () => ({
      present: false,
      evidence:
        "claiming needs a person's platform session and passkey; the harness stops at claim.required",
    }),
  },
  {
    name: "approval-automation",
    lane: "Shop and harness",
    what: "the harness answers an approval as a person with a passkey (§4)",
    probe: async () => ({
      present: false,
      evidence:
        "the harness signs an approver in only once the approval page exists; built after the Decisions lane",
    }),
  },
];

export const capabilityNames = (): ReadonlyArray<string> =>
  DEFINITIONS.map((definition) => definition.name);

/** Probe every capability once, on a project made for it. */
export async function probeCapabilities(
  zitadel: Zitadel,
): Promise<ReadonlyMap<string, ProbeResult>> {
  const created = await zitadel.createProject(`capability-probe-${Date.now()}`, [
    "http://localhost:3003",
  ]);
  const variables = Object.fromEntries(
    Object.values(SHOP_CLIENTS).map((entry) => [
      entry.variable,
      { value: `probe-${entry.slug}-secret-0123456789`, secret: true },
    ]),
  );
  const set = await zitadel.call(created.secret, "setVariables", { body: variables });
  if (!set.ok) {
    throw new Error(
      `the probe project could not hold the clients' secrets: ${set.text.slice(0, 300)}`,
    );
  }
  const project = {
    id: created.id,
    secret: created.secret,
    tools: new Set(await zitadel.tools(created.secret)),
  };
  const results = new Map<string, ProbeResult>();
  for (const { probe, ...capability } of DEFINITIONS) {
    const outcome = await probe(zitadel, project).catch((error: unknown) => ({
      present: false,
      evidence: `probe failed: ${error instanceof Error ? error.message : String(error)}`,
    }));
    results.set(capability.name, { ...capability, ...outcome });
  }
  return results;
}

/** The capabilities `needed` that the server lacks, each with its lane and evidence; empty when all are there. */
export function missing(
  probed: ReadonlyMap<string, ProbeResult>,
  needed: ReadonlyArray<string>,
): ReadonlyArray<ProbeResult> {
  return needed
    .map((name) => {
      const found = probed.get(name);
      if (found === undefined) {
        throw new Error(`unknown capability ${name}; known: ${capabilityNames().join(", ")}`);
      }
      return found;
    })
    .filter((result) => !result.present);
}

export const pendingReason = (lacking: ReadonlyArray<ProbeResult>): string =>
  `pending: ${lacking.map((result) => `${result.name} (${result.lane} lane: ${result.evidence})`).join("; ")}`;
