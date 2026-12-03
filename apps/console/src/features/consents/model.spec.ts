import { describe, expect, it } from "vitest";

import { type Consent, type PersonalAccessToken, clientLabel, connectedApps } from "./model";

describe("clientLabel", () => {
  it("names a client document by its host, as the consent screen does", () => {
    expect(clientLabel("https://claude.ai/oauth/claude-code-client-metadata")).toEqual({
      name: "claude.ai",
      url: true,
    });
    expect(clientLabel("http://localhost:3000/client.json")).toEqual({
      name: "localhost:3000",
      url: true,
    });
  });

  it("shows any other client ID as it is", () => {
    expect(clientLabel("cli")).toEqual({ name: "cli", url: false });
    expect(clientLabel("348120938412093@app")).toEqual({ name: "348120938412093@app", url: false });
    // A scheme that is no web address is a client ID, not a host to show.
    expect(clientLabel("urn:example:client")).toEqual({ name: "urn:example:client", url: false });
  });
});

describe("connectedApps", () => {
  const AGENT = "https://agent.example.com/oauth/client-metadata.json";
  const now = new Date("2026-12-03T12:00:00Z");

  function consent(overrides: Partial<Consent> = {}): Consent {
    return {
      id: "consent_1",
      client_id: AGENT,
      resource: "https://zitadel.example.com/api/v1",
      scopes: ["user.read"],
      declined_scopes: [],
      created_at: "2026-11-20T10:00:00Z",
      updated_at: "2026-11-20T10:00:00Z",
      expires_at: "2027-02-18T10:00:00Z",
      ...overrides,
    };
  }

  function token(overrides: Partial<PersonalAccessToken> = {}): PersonalAccessToken {
    return {
      id: "tkn_1",
      name: "ci",
      scopes: ["project.read"],
      created_at: "2026-11-21T10:00:00Z",
      expires_at: "2027-01-01T10:00:00Z",
      client_id: AGENT,
      ...overrides,
    };
  }

  it("makes one app of a client's consents for each API, so Revoke ends them all", () => {
    const apps = connectedApps(
      [
        consent({
          id: "consent_2",
          resource: "https://zitadel.example.com/api/v1/mcp",
          scopes: ["user.read", "project.write"],
          created_at: "2026-11-25T10:00:00Z",
        }),
        consent({ id: "consent_3", client_id: "cli", scopes: [] }),
        consent(),
      ],
      [],
      now,
    );

    expect(apps.map((app) => app.clientId)).toEqual([AGENT, "cli"]);
    expect(apps[0]?.consents.map((c) => c.id)).toEqual(["consent_2", "consent_1"]);
    expect(apps[0]?.scopes).toEqual(["user.read", "project.write"]);
    // First allowed: the earliest of its consents.
    expect(apps[0]?.allowedAt).toBe("2026-11-20T10:00:00Z");
  });

  it("names the personal access tokens the app created that still work", () => {
    const [app] = connectedApps(
      [consent()],
      [
        token(),
        token({ id: "tkn_2", expires_at: "2026-12-01T10:00:00Z" }),
        token({ id: "tkn_3", client_id: "cli" }),
        token({ id: "tkn_4", client_id: null }),
      ],
      now,
    );

    expect(app?.tokens?.map((t) => t.id)).toEqual(["tkn_1"]);
  });

  it("leaves the tokens unknown when they could not be read", () => {
    expect(connectedApps([consent()], undefined, now)[0]?.tokens).toBeUndefined();
  });
});
