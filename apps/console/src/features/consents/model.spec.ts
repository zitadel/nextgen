import { describe, expect, it } from "vitest";

import { clientLabel } from "./model";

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
