import { isFileSafe, pathOf, variablesIn } from "./resources.ts";

describe("isFileSafe", () => {
  it.each(["human-user", "default-login", "sign_up", "google", "a.b"])("accepts %s", (handle) => {
    expect(isFileSafe(handle)).toBe(true);
  });

  it.each(["../etc", "a/b", "a\\b", "", ".hidden", "a..b"])("refuses %j", (handle) => {
    expect(isFileSafe(handle)).toBe(false);
  });
});

describe("pathOf", () => {
  it("puts a listed kind in its directory and a single kind in its file", () => {
    expect(pathOf("flow_definition", "default-login")).toBe("flows/default-login.json");
    expect(pathOf("branding", "default")).toBe("branding.json");
  });
});

describe("variablesIn", () => {
  it("lists every referenced variable once, sorted", () => {
    const names = variablesIn([
      {
        kind: "idp",
        handle: "google",
        document: { oidc: { client_id: "${{ GOOGLE_ID }}", client_secret: "${{GOOGLE_SECRET}}" } },
      },
      {
        kind: "application",
        handle: "shop",
        document: { secret: "${{ GOOGLE_ID }}", name: "$ {{ NO }}" },
      },
    ]);
    expect(names).toEqual(["GOOGLE_ID", "GOOGLE_SECRET"]);
  });
});
