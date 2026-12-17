import { describe, expect, it } from "vitest";

import ConnectionAdd from "@/cli/commands/connection/add";
import {
  checkGivenCustomFlags,
  customExample,
  ENABLE_FLAG_KEYS,
  customFlagValues,
  ENABLE_FLAG_NAMES,
  givenCustomFlags,
  IdpError,
  loopbackIssuerWarning,
  selectionFromFlags,
} from "@/lib/idp";

const flag = ENABLE_FLAG_NAMES;

const valid = {
  slug: "acme-sso",
  displayName: "Acme SSO",
  issuer: "https://sso.acme.example",
};

/** The connection a command line describes, as the command would see it. */
function custom(values: Parameters<typeof selectionFromFlags>[1], names = flag) {
  const selection = selectionFromFlags("oidc", values, names, "e.g.");
  if (selection.kind !== "custom") {
    throw new Error("expected a custom selection");
  }
  return selection.connection;
}

function refusal(run: () => unknown): IdpError {
  try {
    run();
  } catch (error) {
    if (error instanceof IdpError) {
      return error;
    }
    throw error;
  }
  throw new Error("expected a refusal");
}

describe("selectionFromFlags for a custom connection", () => {
  it("returns the connection with the default scopes when none were named", () => {
    expect(custom(valid)).toEqual({
      ...valid,
      scopes: ["openid", "profile", "email"],
    });
  });

  it("splits scopes on spaces and commas and drops repeats", () => {
    const connection = custom({ ...valid, scopes: "openid, email  groups,openid" });

    expect(connection.scopes).toEqual(["openid", "email", "groups"]);
  });

  it("trims what was typed", () => {
    const connection = custom({
      slug: " acme-sso ",
      displayName: " Acme SSO ",
      issuer: " https://sso.acme.example ",
    });

    expect(connection).toMatchObject(valid);
  });

  it("names every missing setting at once, with an example to copy", () => {
    const error = refusal(() => selectionFromFlags("oidc", {}, flag, "oidc ..."));

    expect(error.code).toBe("E_VALIDATION");
    expect(error.message).toBe("A custom connection needs --slug, --display-name, --issuer");
    expect(error.reason).toBe("connection-oidc-incomplete");
    expect(error.details).toEqual({
      missing: ["--slug", "--display-name", "--issuer"],
      example: "oidc ...",
    });
  });

  it.each([
    ["an uppercase slug", { slug: "Acme" }, "--slug"],
    ["a slug starting with a dash", { slug: "-acme" }, "--slug"],
    ["a slug with a space", { slug: "acme sso" }, "--slug"],
    ["a slug over 64 characters", { slug: "a".repeat(65) }, "--slug"],
    ["the name of a built-in provider", { slug: "google" }, "built-in provider"],
    ["the name oidc, which is not a connection", { slug: "oidc" }, "built-in provider"],
    ["a blank display name", { displayName: "  " }, "--display-name"],
    ["a display name over 256 characters", { displayName: "x".repeat(257) }, "--display-name"],
    ["an http issuer", { issuer: "http://sso.acme.example" }, "--issuer"],
    ["an issuer that is not a url", { issuer: "sso.acme.example" }, "--issuer"],
    ["scopes without openid", { scopes: "profile email" }, "must include openid"],
    ["scopes that name nothing", { scopes: "," }, "at least one scope"],
  ])("refuses %s", (_name, over, expected) => {
    const error = refusal(() => custom({ ...valid, ...over }));

    expect(error.code).toBe("E_VALIDATION");
    expect(error.reason).toBe("connection-setting-invalid");
    expect(error.message).toContain(expected);
  });

  it("accepts http on localhost, for a stand-in provider", () => {
    expect(custom({ ...valid, issuer: "http://localhost:9100" }).issuer).toBe(
      "http://localhost:9100",
    );
  });

  it("names the flag the way the calling command spells it", () => {
    const other = {
      provider: "--sso",
      slug: "--sso-slug",
      displayName: "--sso-display-name",
      issuer: "--sso-issuer",
      scopes: "--sso-scopes",
    };

    expect(refusal(() => selectionFromFlags("oidc", {}, other, "e.g.")).message).toContain(
      "--sso-slug, --sso-display-name, --sso-issuer",
    );
  });
});

describe("selectionFromFlags for a catalog provider", () => {
  it("is just the provider, named", () => {
    expect(selectionFromFlags("google", {}, flag, "e.g.")).toEqual({
      kind: "catalog",
      id: "google",
    });
  });

  it("refuses a custom setting the provider would ignore", () => {
    const error = refusal(() =>
      selectionFromFlags("google", { issuer: "https://x.example", scopes: "openid" }, flag, "e.g."),
    );

    expect(error.message).toBe("--issuer, --scopes only applies to a custom connection");
    expect(error.reason).toBe("connection-settings-need-oidc");
    expect(error.details).toEqual({ flags: ["--issuer", "--scopes"], provider: "<provider>" });
  });

  it("refuses a name nothing answers to", () => {
    expect(refusal(() => selectionFromFlags("okta", {}, flag, "e.g.")).message).toBe(
      "Unknown provider okta",
    );
  });
});

describe("customFlagValues", () => {
  it("reads the settings as a command reads its flags, by the key each defines", () => {
    expect(
      customFlagValues(
        {
          slug: "a",
          displayName: "A",
          issuer: "https://a.example",
        },
        ENABLE_FLAG_KEYS,
      ),
    ).toEqual({
      slug: "a",
      displayName: "A",
      issuer: "https://a.example",
      scopes: undefined,
    });
  });
});

describe("the flag keys and the names built from them", () => {
  it.each([["enable", ENABLE_FLAG_KEYS, ENABLE_FLAG_NAMES]])(
    "name each %s flag after its key",
    (_command, keys, names) => {
      expect(names).toEqual(
        Object.fromEntries(
          Object.entries(keys).map(([setting, key]) => {
            // The provider is the command's argument, the rest are flags.
            return [setting, setting === "provider" ? `<${key}>` : `--${key}`];
          }),
        ),
      );
    },
  );

  it("defines every enable key as a flag or the argument of connection add", () => {
    expect([...Object.keys(ConnectionAdd.flags), ...Object.keys(ConnectionAdd.args)]).toEqual(
      expect.arrayContaining(Object.values(ENABLE_FLAG_KEYS)),
    );
  });
});

describe("givenCustomFlags", () => {
  it("names the settings that were given, as the command spells them", () => {
    expect(givenCustomFlags({ slug: "a", scopes: "openid" }, ENABLE_FLAG_NAMES)).toEqual([
      "--slug",
      "--scopes",
    ]);
  });
});

describe("checkGivenCustomFlags", () => {
  it("accepts settings that are valid and ignores those that were not given", () => {
    expect(() => checkGivenCustomFlags({ slug: "acme-sso" }, flag)).not.toThrow();
  });

  it.each([
    ["slug", { slug: "Acme" }, "--slug"],
    ["display name", { displayName: "  " }, "--display-name"],
    ["issuer", { issuer: "http://sso.acme.example" }, "--issuer"],
    ["scopes", { scopes: "profile" }, "--scopes"],
  ])("names the flag of an invalid %s", (_setting, values, expected) => {
    const error = refusal(() => checkGivenCustomFlags(values, flag));

    expect(error.message).toContain(expected);
  });

  it("does not insist on the settings it was not given", () => {
    expect(() => checkGivenCustomFlags({}, flag)).not.toThrow();
  });
});

describe("loopbackIssuerWarning", () => {
  it("warns about an issuer on this machine and names the allow list", () => {
    const selection = selectionFromFlags(
      "oidc",
      { ...valid, issuer: "http://localhost:9100" },
      flag,
      "e.g.",
    );

    expect(loopbackIssuerWarning(selection)).toContain("NEXTGEN_HTTPCLIENT_ALLOW_LIST");
    expect(loopbackIssuerWarning(selection, "unknown")).toContain("NEXTGEN_HTTPCLIENT_ALLOW_LIST");
  });

  it("is silent on a local server that may fetch from loopback", () => {
    const selection = selectionFromFlags(
      "oidc",
      { ...valid, issuer: "http://localhost:9100" },
      flag,
      "e.g.",
    );

    expect(loopbackIssuerWarning(selection, "allowed")).toBeUndefined();
  });

  it("points a container server at the process runtime", () => {
    const selection = selectionFromFlags(
      "oidc",
      { ...valid, issuer: "http://localhost:9100" },
      flag,
      "e.g.",
    );

    expect(loopbackIssuerWarning(selection, "container")).toContain("binary runtime");
  });

  it.each(["container", "unknown"] as const)(
    "spells no command in backticks when the reach is %s",
    (reach) => {
      const selection = selectionFromFlags(
        "oidc",
        { ...valid, issuer: "http://localhost:9100" },
        flag,
        "e.g.",
      );

      expect(loopbackIssuerWarning(selection, reach)).not.toContain("`");
    },
  );

  it("says nothing about an issuer elsewhere or about a catalog provider", () => {
    expect(loopbackIssuerWarning(selectionFromFlags("oidc", valid, flag, "e.g."))).toBeUndefined();
    expect(loopbackIssuerWarning(selectionFromFlags("google", {}, flag, "e.g."))).toBeUndefined();
  });
});

describe("customExample", () => {
  it("spells the example with the flag names it is given", () => {
    const renamed = {
      provider: "<which>",
      slug: "--conn-slug",
      displayName: "--label",
      issuer: "--idp",
      scopes: "--asks",
    };

    expect(customExample(renamed)).toBe(
      "oidc --conn-slug acme-sso --label 'Acme SSO' --idp https://sso.acme.example",
    );
  });

  it("adds the scopes only when asked", () => {
    expect(customExample(ENABLE_FLAG_NAMES, true)).toContain(
      "--scopes 'openid profile email groups'",
    );
  });

  it("leaves the scopes out otherwise", () => {
    expect(customExample(ENABLE_FLAG_NAMES)).not.toContain("--scopes");
  });

  it("is what connection add shows as its examples", () => {
    expect(ConnectionAdd.examples.join("\n")).toContain(customExample(ENABLE_FLAG_NAMES));
  });
});
