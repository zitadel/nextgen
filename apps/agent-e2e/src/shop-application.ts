/**
 * Shop's application document, as contracts §1 and §3 write it: the three
 * clients, the MCP API with its scopes, and the refund action with the
 * story's rules. The probes apply parts of it; the `shop-application` setup
 * applies all of it.
 */
export const SHOP_URL = process.env.SHOP_URL ?? "http://localhost:3003";

export const REFUND_RULES = [
  { name: "small", when: "context.amount <= 500", decide: "allow" },
  { name: "medium", when: "context.amount <= 5000", decide: "ask", approvals: 1 },
  { name: "large", decide: "deny" },
] as const;

/**
 * Shop's authorization model (on-ramp §5): a store's managers, and the store
 * that took each order. A manager of the order's store may refund it.
 */
export const SHOP_MODEL = `model
  schema 1.1
type user
type client
type team
  relations
    define member: [user]
type store
  relations
    define manager: [user, team#member]
type order
  relations
    define store: [store]
    define can_refund: manager from store
`;

/** A store manager's refund: allowed when Zitadel's relations say they run the order's store. */
export const STORE_REFUND_RULES = [
  {
    name: "store_manager",
    when: 'allowed("can_refund", "order:" + context.order_id)',
    decide: "allow",
  },
  { name: "not_manager", decide: "deny" },
] as const;

/** The `store_refund.create` action Shop's `refund_store_order` tool asks for. */
export const STORE_REFUND_ACTION = {
  name: "store_refund.create",
  description: "Refund an order of a store you run",
  scope: "refunds.write",
  context: { amount: "number", currency: "string", order_id: "string" },
  rules: STORE_REFUND_RULES,
} as const;

/**
 * A password reset by email (on-ramp §4): the user proves the mailbox of
 * their verified email with a code, then sets a new password. Shop's users
 * live in the default schema, `human-user`.
 */
export const PASSWORD_RESET_FLOW = {
  name: "password-reset",
  user_schema: "human-user",
  purposes: { recovery: "forgot" },
  steps: [
    {
      name: "forgot",
      fields: ["email"],
      actions: [{ name: "send", kind: "email_code" }],
      transitions: { send: { target: "new_password" }, totp_required: { target: "totp" } },
    },
    {
      name: "totp",
      actions: [{ name: "check", kind: "totp" }],
      transitions: { check: { target: "new_password" } },
    },
    {
      name: "new_password",
      fields: ["x-auth-methods#password"],
      on_success: "set_password",
      actions: [{ name: "submit", kind: "submit" }],
      transitions: { submit: { target: "done" } },
    },
    { name: "done", complete: "show" },
  ],
} as const;

/** Shop vouches with its `web` client, the one its SDK holds (on-ramp §2). */
export const SHOP_VOUCH = { clients: ["web"], create: "auto" } as const;

/** Each client's `client_id`, and the variable that holds its secret (a release names, never holds, a secret). */
export const SHOP_CLIENTS = {
  web: { slug: "web", clientId: "shop-web", variable: "SHOP_WEB_SECRET" },
  supportAgent: {
    slug: "support-agent",
    clientId: "shop-support-agent",
    variable: "SHOP_SUPPORT_AGENT_SECRET",
  },
  api: { slug: "mcp", clientId: "shop-mcp", variable: "SHOP_MCP_SECRET" },
} as const;

const client = (key: keyof typeof SHOP_CLIENTS) => ({
  slug: SHOP_CLIENTS[key].slug,
  client_id: SHOP_CLIENTS[key].clientId,
  secret: `\${{ ${SHOP_CLIENTS[key].variable} }}`,
  type: "confidential",
});

/**
 * Which parts of the document to include, so each lane's probe asks for only
 * what that lane adds. `agentClients` adds the support agent and the MCP
 * server's own client: ordinary entries in `clients` with the
 * client_credentials and token-exchange grant types (Delegation). `actions`
 * adds `apis[].actions` with their rules (Decisions).
 */
export interface ShopApplicationParts {
  readonly apis?: boolean;
  readonly agentClients?: boolean;
  readonly actions?: boolean;
  /**
   * `vouch` (on-ramp §2): Shop's `web` client may vouch for a user signed in
   * to Shop already, and an unknown user is created. Off by default: the MVP
   * journeys do not vouch.
   */
  readonly vouch?: boolean;
  /**
   * `storeRefunds` (on-ramp §5): the `store_refund.create` action, whose rule
   * asks the project's model. Needs {@link SHOP_MODEL} in the same login config.
   */
  readonly storeRefunds?: boolean;
}

export function shopApplication(
  shopUrl = SHOP_URL,
  parts: ShopApplicationParts = {},
): Record<string, unknown> {
  const {
    apis = true,
    agentClients = true,
    actions = true,
    vouch = false,
    storeRefunds = false,
  } = parts;
  return {
    slug: "shop",
    name: "Shop",
    ...(vouch ? { vouch: SHOP_VOUCH } : {}),
    clients: [
      {
        ...client("web"),
        grant_types: ["authorization_code", "refresh_token"],
        redirect_uris: [`${shopUrl}/callback`],
      },
      ...(agentClients
        ? [
            {
              ...client("supportAgent"),
              grant_types: [
                "client_credentials",
                "urn:ietf:params:oauth:grant-type:token-exchange",
              ],
            },
            { ...client("api"), grant_types: ["client_credentials"] },
          ]
        : []),
    ],
    ...(apis
      ? {
          apis: [
            {
              slug: "support",
              identifier: `${shopUrl}/mcp`,
              kind: "mcp",
              name: "Shop support",
              third_party: true,
              access_token_lifetime: "5m",
              clients: agentClients ? ["mcp"] : [],
              scopes: [
                { name: "orders.read", description: "See your orders" },
                { name: "refunds.write", description: "Refund your orders" },
              ],
              ...(actions
                ? {
                    actions: [
                      {
                        name: "refund.create",
                        description: "Refund an order",
                        scope: "refunds.write",
                        context: { amount: "number", currency: "string", order_id: "string" },
                        rules: REFUND_RULES,
                      },
                      ...(storeRefunds ? [STORE_REFUND_ACTION] : []),
                    ],
                  }
                : {}),
            },
          ],
        }
      : {}),
  };
}
