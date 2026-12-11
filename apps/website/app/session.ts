// The front page's agent session (agent-session.tsx): five asks a person
// types to the agent they already use, the calls it makes to Zitadel's MCP
// server, and what came of each. The asks follow the founder's five beats,
// in his order: add a login, let your users' agents in, investigate, connect
// a customer, attach applications. The story is the MVP's test (a sample
// product, Shop, with an MCP server and a support agent that issues
// refunds), so it shows what the MVP ships, not a recording: the tool and
// skill names are the MCP server's on the MVP branch (operation IDs in
// apps/api/api/openapi, skills in apps/api/internal/mcp/skills). Replace it
// with a recorded run once the MVP runs end to end (AGENTS.md).

export type SessionCall = {
  /**
   * A tool or skill on Zitadel's MCP server; with `by: "repo"` what the agent
   * did in the repo, with `by: "you"` what a person did.
   */
  name: string;
  /** What came back, in a few words. */
  note: string;
  by?: "zitadel" | "repo" | "you";
};

export type SessionBeat = {
  /** The tab's name. */
  label: string;
  ask: string;
  calls: readonly SessionCall[];
  result: string;
  /** What it ends in, as the card on the window's edge once the result is in. */
  done: { title: string; note: string };
};

// An example, not a recording, and the title says so.
export const SESSION_TITLE = "~/shop · example session";

export const SESSION: readonly SessionBeat[] = [
  {
    label: "Add sign-in",
    ask: "Add sign-in to Shop. Passkeys first.",
    calls: [
      { name: "createProject", note: "project shop, not claimed yet" },
      { name: "applyLoginConfig", note: "passkeys, then passwords: live" },
      { name: "skill zitadel-nextjs", note: "the login added to app/sign-in" },
    ],
    result:
      "Sign-in works on localhost:3000, passkeys first. Claim the project when you want it in your account.",
    done: { title: "Welcome, Dana", note: "Signed in with a passkey, no password" },
  },
  {
    label: "Let agents in",
    ask: "Let my users connect their own agents to Shop's MCP server.",
    calls: [
      { name: "skill zitadel-mcp-server", note: "protect an MCP server" },
      { name: "applyLoginConfig", note: "API shop-mcp: read orders, refund orders" },
      { name: "edit mcp/server.ts", note: "every tool call checks its token", by: "repo" },
    ],
    result:
      "Your users' agents can sign in to Shop's MCP server now. Each user sees what an agent asks for and allows it.",
    done: { title: "Dana allowed Claude", note: "Her Shop orders: see and refund" },
  },
  {
    label: "Investigate",
    ask: "Who let the support agent refund $900 for Dana?",
    calls: [
      { name: "listEvents", note: "Dana's refund: decision asked, then approved" },
      { name: "getDelegation", note: "Dana → support agent, refunds, since 2 Dec" },
    ],
    result:
      "Dana let the support agent handle refunds on 2 Dec. $900 is over Shop's $500 limit, so it asked a person, and Priya approved it with a passkey at 02:14. I can revoke Dana's delegation if it looks wrong.",
    done: { title: "Every step was allowed", note: "Dana allowed it. Priya approved it." },
  },
  {
    label: "Connect Okta",
    ask: "Acme wants to sign in with their Okta.",
    calls: [
      { name: "skill zitadel-team-sso", note: "connect a customer's Okta" },
      { name: "setTeamConnection", note: "team acme: Acme's Okta, waits for approval" },
      { name: "approved", note: "with a passkey, on Zitadel's page", by: "you" },
    ],
    result: "People with an @acme.com address see Continue with Acme now. Nobody else does.",
    done: { title: "Signed in as sam@acme.com", note: "Team Acme, with Acme's Okta" },
  },
  {
    label: "Add applications",
    ask: "Our partner portal and the support agent should sign in through Shop.",
    calls: [
      { name: "applyLoginConfig", note: "applications partner-portal and support-agent" },
      { name: "queryApplications", note: "4 applications trust Shop's project" },
    ],
    result:
      "The partner portal signs people in through Shop. The support agent acts for a user only when that user allowed it.",
    done: { title: "Signed in with Shop", note: "Partner portal · 4 applications trust Shop" },
  },
];
