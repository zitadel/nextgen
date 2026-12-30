import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { ConfigurationError } from "../../src/configuration";
import { listChecks, type ListedCheck } from "../../src/list";

/** What a configuration under test holds, beside a password sign-up. */
interface Shape {
  /** Properties the schema requires. */
  required?: string[];
  /** Connections, by slug, each with what it maps and the template it comes from. */
  connections?: Record<string, { template?: string; mapping?: Record<string, string> }>;
  /** What people can sign in with; a password and a passkey when left out. */
  methods?: ("password" | "passkey")[];
  /** Leaves out the flow, so that the sign-in calls are walked. */
  calls?: true;
  /** Whether the authentication policy turns MFA on. */
  mfa?: boolean;
  /** A step that lets people create a passkey. */
  passkeys?: boolean;
  /** What `checks.json` promises. */
  promises?: unknown[];
  /** The app `checks.json` names, which draws the login itself. */
  app?: Record<string, string>;
}

const folders: string[] = [];

/** A folder that holds a `.zitadel/` of the given shape. */
async function configuration(shape: Shape = {}): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "checks-list-"));
  folders.push(dir);
  const put = async (file: string, content: unknown): Promise<void> => {
    const path = join(dir, ".zitadel", file);
    await mkdir(join(path, ".."), { recursive: true });
    await writeFile(path, typeof content === "string" ? content : JSON.stringify(content));
  };
  await put("schemas/user.json", {
    objectType: "human-user",
    properties: { email: { type: "string", format: "email" }, first_name: { type: "string" } },
    required: shape.required ?? ["email"],
    "x-identifier": "email",
    "x-auth-methods": Object.fromEntries(
      (shape.methods ?? ["password", "passkey"]).map((method) => [method, { enabled: true }]),
    ),
  });
  const flow = {
    user_schema: "human-user",
    purposes: { login: "identifier", register: "register" },
    steps: [
      { name: "identifier", actions: [{ name: "next", kind: "submit" }] },
      {
        name: "register",
        fields: [{ name: "password" }],
        actions: shape.passkeys
          ? [{ name: "passkey", kind: "passkey_register" }]
          : [{ name: "next", kind: "submit" }],
      },
    ],
  };
  if (!shape.calls) {
    await put("flows/login.json", flow);
  }
  for (const [slug, connection] of Object.entries(shape.connections ?? {})) {
    await put(`connections/${slug}.json`, {
      slug,
      protocol: "oidc",
      ...(connection.template ? { template: connection.template } : {}),
      claim_mapping: connection.mapping ?? {},
    });
  }
  if (shape.mfa) {
    await put("policies/authentication.json", { config: { mfa_enforced: true } });
  }
  if (shape.promises || shape.app) {
    await put("checks.json", { promises: shape.promises, app: shape.app });
  }
  return dir;
}

const ids = (checks: ListedCheck[]): string[] => checks.map((check) => check.id);
const named = (checks: ListedCheck[], id: string): ListedCheck => {
  const check = checks.find((candidate) => candidate.id === id);
  if (!check) {
    throw new Error(`no check ${id} in ${ids(checks).join(", ")}`);
  }
  return check;
};

afterEach(async () => {
  await Promise.all(folders.splice(0).map((dir) => rm(dir, { recursive: true, force: true })));
});

describe("listChecks", () => {
  it("lists what a run of the configuration alone makes, in the run's order", async () => {
    const checks = await listChecks({ configDir: await configuration() });

    expect(ids(checks)).toEqual([
      "apply:change",
      "signup:password",
      "signin:password",
      "profile:password",
    ]);
    expect(named(checks, "signup:password")).toMatchObject({
      group: "new",
      title: "A new person can sign up with a password",
      asserts: [
        "They get a session, proven with a password.",
        "The user holds a value for every property .zitadel/schemas/user.json requires: email.",
      ],
    });
    expect(named(checks, "profile:password").title).toBe(
      "Someone who holds only a password can sign in",
    );
  });

  it("has new people sign up with a passkey where there are no passwords", async () => {
    const change = await configuration({ calls: true, methods: ["passkey"] });

    const checks = await listChecks({ configDir: change, baselineDir: change, revert: true });

    expect(ids(checks)).toEqual([
      "apply:before",
      "apply:change",
      "signup:passkey",
      "signin:passkey",
      "existing:passkey",
      "profile:passkey",
      "apply:revert",
      "revert:existing:passkey",
      "revert:profile:passkey",
      "revert:new:passkey",
    ]);
    expect(named(checks, "signup:passkey")).toMatchObject({
      title: "A new person can sign up with a passkey",
      asserts: expect.arrayContaining(["They get a session, proven with a passkey."]),
    });
    expect(named(checks, "existing:passkey").notes[0]).toContain("with a passkey and no password");
  });

  it("still tries a password that a change takes away, or that a promise names", async () => {
    const before = await configuration({ calls: true });
    const change = await configuration({ calls: true, methods: ["passkey"] });
    const promising = await configuration({
      calls: true,
      methods: ["passkey"],
      promises: [{ name: "no-passwords", who: "new", with: "password", ends: "refused" }],
    });

    for (const options of [{ configDir: change, baselineDir: before }, { configDir: promising }]) {
      const checks = await listChecks(options);
      const signUps = ids(checks).filter((id) => id.startsWith("signup:"));
      expect(signUps).toEqual(["signup:password", "signup:passkey"]);
      expect(named(checks, "signup:password").notes[0]).toContain(
        "not how the configuration has new people sign up",
      );
    }
  });

  it("says that nobody signs in again unless the sign-up before it got in", async () => {
    const checks = await listChecks({ configDir: await configuration() });

    expect(named(checks, "signin:password")).toMatchObject({
      asserts: expect.arrayContaining([
        "The session is for the account they signed up with, not for another one.",
      ]),
      notes: ["Runs when the sign-up before it got in."],
    });
  });

  it("names every property the schema requires, and holds only new people to them", async () => {
    const dir = await configuration({ required: ["email", "first_name"] });

    const checks = await listChecks({ configDir: dir });

    expect(named(checks, "signup:password").asserts).toContain(
      "The user holds a value for every property .zitadel/schemas/user.json requires: email, first_name.",
    );
    const returning = named(checks, "profile:password");
    expect(returning.asserts.join(" ")).not.toContain("first_name");
    expect(returning.notes).toContain(
      "Warns, and still passes, when the user lacks a property the schema requires (email, first_name) and no step asks for it.",
    );
  });

  it("lists a sign-up and a sign-in for each connection, with the claims it maps", async () => {
    const dir = await configuration({
      connections: {
        google: { template: "google", mapping: { email: "email", first_name: "given_name" } },
        acme: { mapping: { email: "mail" } },
      },
    });

    const checks = await listChecks({ configDir: dir });

    expect(ids(checks)).toEqual([
      "apply:change",
      "signup:password",
      "signin:password",
      "signup:acme",
      "signin:acme",
      "signup:google",
      "signin:google",
      "profile:password",
    ]);
    const google = named(checks, "signup:google");
    expect(google.asserts).toEqual([
      "They get a session, proven through google.",
      "The user holds a value for every property .zitadel/schemas/user.json requires: email.",
      "Every claim .zitadel/connections/google.json maps is stored where it says: email from email, first_name from given_name.",
    ]);
    expect(google.notes[0]).toContain("sends only the claims google sends");
    expect(named(checks, "signup:acme").notes[0]).toBe(
      "A stand-in answers for acme, and sends every claim the mapping names.",
    );
    // Claims are what a sign-up shows: signing in again does not read them.
    expect(named(checks, "signin:google").asserts.join(" ")).not.toContain("claim");
  });

  it("holds every session to two factor types when MFA is on, and lists the skip-link check", async () => {
    const checks = await listChecks({ configDir: await configuration({ mfa: true }) });

    expect(ids(checks)).toContain("mfa");
    for (const id of ["signup:password", "signin:password", "profile:password"]) {
      expect(named(checks, id).asserts).toContain(
        "The session holds two factor types, because the authentication policy sets mfa_enforced.",
      );
    }
    expect(named(checks, "mfa").asserts[0]).toContain("error.unmet_authentication_requirements");
  });

  it("leaves the skip-link check out when MFA is off", async () => {
    const checks = await listChecks({ configDir: await configuration() });

    expect(ids(checks)).not.toContain("mfa");
    expect(named(checks, "signup:password").asserts.join(" ")).not.toContain("factor");
  });

  it("lists the returning users a configuration gives rise to", async () => {
    const checks = await listChecks({ configDir: await configuration({ passkeys: true }) });

    expect(ids(checks)).toEqual(
      expect.arrayContaining(["profile:password", "profile:password+passkey"]),
    );
    expect(named(checks, "profile:password+passkey").asserts[0]).toBe(
      "They get a session, proven with their password or their passkey.",
    );
  });

  it("adds the people from before the change when there is a baseline", async () => {
    const before = await configuration({ connections: { google: { template: "google" } } });
    const change = await configuration({ connections: { google: { template: "google" } } });

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(ids(checks)).toEqual([
      "apply:before",
      "apply:change",
      "signup:password",
      "signin:password",
      "signup:google",
      "signin:google",
      "existing:password",
      "existing:google",
      "profile:password",
    ]);
    expect(named(checks, "existing:password").notes[0]).toBe(
      "They sign up under the configuration before the change, with the shortest password its policy allows, and sign in under the change.",
    );
    expect(named(checks, "profile:password")).toMatchObject({
      title: "Someone who holds only a password can still sign in",
      notes: expect.arrayContaining([
        "The run creates them through the API, under the configuration before the change, holding only a password.",
      ]),
    });
  });

  it("takes the returning users from the configuration before the change", async () => {
    const before = await configuration({ passkeys: true });
    const change = await configuration();

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(ids(checks)).toContain("profile:password+passkey");
  });

  it("lists what the change takes away as checks that fail until accepted", async () => {
    const before = await configuration({ mfa: true, connections: { google: {} } });
    const change = await configuration();

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(named(checks, "mfa-off")).toMatchObject({
      group: "removed",
      title: "The change turns MFA off",
      asserts: [
        "MFA is still required. The files show the change turns it off, so this check fails until it is accepted by name.",
      ],
    });
    expect(named(checks, "connection-off:google").asserts[0]).toContain(
      "The google connection is still there.",
    );
    // Whoever accepts the removal accepts the lockout of the people who used it.
    expect(named(checks, "existing:google").notes).toContain(
      "Accepting connection-off:google accepts this check too.",
    );
    expect(ids(checks)).not.toContain("signup:google");
  });

  it("keeps a connection called password apart from the password", async () => {
    const dir = await configuration({ connections: { password: {} } });

    const checks = await listChecks({ configDir: dir, baselineDir: dir });

    expect(new Set(ids(checks)).size).toBe(checks.length);
    expect(named(checks, "signup:connection:password").title).toBe(
      "A new person can sign up with the password connection",
    );
    expect(ids(checks)).toEqual(
      expect.arrayContaining([
        "signup:password",
        "existing:password",
        "existing:connection:password",
      ]),
    );
  });

  it("lists the people of every user schema, and a schema the change removes", async () => {
    const before = await configuration();
    const change = await configuration();
    for (const dir of [before, change]) {
      await rm(join(dir, ".zitadel", "flows"), { recursive: true });
    }
    await writeFile(
      join(before, ".zitadel", "schemas", "z-partner.json"),
      JSON.stringify({
        objectType: "partner",
        properties: { email: { type: "string", format: "email" } },
        "x-identifier": "email",
        "x-auth-methods": { password: { enabled: true } },
      }),
    );

    expect(ids(await listChecks({ configDir: before }))).toContain("profile:partner:password");

    const checks = await listChecks({ configDir: change, baselineDir: before });
    expect(named(checks, "schema-off:partner")).toMatchObject({
      group: "removed",
      title: "The change removes the partner schema",
    });
    expect(named(checks, "profile:partner:password").notes).toContain(
      "Accepting schema-off:partner accepts this check too.",
    );
    expect(named(checks, "profile:password").notes.join(" ")).not.toContain("schema-off");
  });

  it("lists the way back only when asked for it, judged by the configuration before the change", async () => {
    const before = await configuration({ required: ["email", "first_name"] });
    const change = await configuration({ connections: { github: { template: "github" } } });

    const without = await listChecks({ configDir: change, baselineDir: before });
    const checks = await listChecks({ configDir: change, baselineDir: before, revert: true });

    expect(ids(without).some((id) => id.includes("revert"))).toBe(false);
    expect(ids(checks).slice(-5)).toEqual([
      "apply:revert",
      "revert:existing:password",
      "revert:profile:password",
      "revert:new:password",
      "revert:new:github",
    ]);
    expect(named(checks, "revert:new:password").asserts).toContain(
      "The user holds a value for every property .zitadel/schemas/user.json requires: email, first_name.",
    );
    expect(named(checks, "revert:new:github").notes).toContain(
      "The configuration before the change has no github connection, so the revert locks them out, and this check fails until it is accepted by name.",
    );
  });

  it("ignores the way back without a baseline to go back to", async () => {
    const checks = await listChecks({ configDir: await configuration(), revert: true });

    expect(ids(checks).some((id) => id.includes("revert"))).toBe(false);
  });

  it("lists each promise last, with the checks it is read from", async () => {
    const dir = await configuration({
      connections: { google: { template: "google", mapping: { first_name: "given_name" } } },
      promises: [
        { name: "google-fills-name", who: "new", with: "google", from_provider: ["first_name"] },
        { name: "two-factors", who: "everyone", factors: 2 },
      ],
    });

    const checks = await listChecks({ configDir: dir });

    expect(ids(checks).slice(-2)).toEqual(["promise:google-fills-name", "promise:two-factors"]);
    expect(named(checks, "promise:google-fills-name")).toMatchObject({
      group: "declared",
      title:
        "Promised (google-fills-name): a new person who signs up with google gets in, with first_name filled in by the provider",
      asserts: [
        "Each of them gets in, and the check they are read from holds.",
        "The provider fills first_name, and no step asks the person for it.",
      ],
      notes: ["Read from what these checks' walks came to: signup:google."],
    });
    expect(named(checks, "promise:two-factors").asserts).toEqual([
      "Every session holds at least two factor types.",
      "The skip-link check (mfa) holds too, so MFA has to be on.",
    ]);
  });

  it("says of a promise nobody stands for whether that fails it", async () => {
    const dir = await configuration({
      promises: [
        { name: "github-gets-in", who: "new", with: "github", ends: "signed_in" },
        { name: "github-is-closed", who: "new", with: "github", ends: "refused" },
      ],
    });

    const checks = await listChecks({ configDir: dir });

    expect(named(checks, "promise:github-gets-in").notes[0]).toMatch(
      /^Nobody in this list stands for them \(.+\), so it fails\.$/,
    );
    expect(named(checks, "promise:github-is-closed").notes[0]).toMatch(/so it is not verified\.$/);
  });

  it("says of a promise about the way back that it needs one", async () => {
    const promises = [{ name: "back-in", who: "password", after: "revert", ends: "signed_in" }];
    const before = await configuration({ promises });
    const change = await configuration({ promises });

    const without = await listChecks({ configDir: change, baselineDir: before });
    const checks = await listChecks({ configDir: change, baselineDir: before, revert: true });

    expect(named(without, "promise:back-in").notes).toEqual([
      "Not verified without the way back: it is read after a revert.",
    ]);
    expect(named(checks, "promise:back-in").notes).toEqual([
      "Read from what these checks' walks came to: revert:profile:password.",
    ]);
  });

  it("still lists a promise the change drops, and one it rewords in both wordings", async () => {
    const before = await configuration({
      promises: [
        { name: "kept-open", who: "new", ends: "signed_in" },
        { name: "factors", who: "everyone", factors: 1 },
      ],
    });
    const change = await configuration({
      promises: [{ name: "factors", who: "password", factors: 1 }],
    });

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(named(checks, "promise:kept-open").notes).toContain(
      "The change removes this promise from checks.json. It is still checked, and fails until it is accepted by name, even while it holds.",
    );
    expect(named(checks, "promise-before:factors").notes).toContain(
      "Checked as checks.json worded it before the change.",
    );
    expect(ids(checks)).toContain("promise:factors");
  });

  it("says on a derived check that a promise in force expects a refusal there", async () => {
    const promises = [{ name: "closed", who: "new", does: "sign_up", ends: "refused" }];
    const before = await configuration({ promises });
    const change = await configuration({ promises });

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(named(checks, "signup:password").notes).toContain(
      'The promise "closed" says they must be refused. Refused, this check passes under a title that says so. When they get in, the promise fails.',
    );
    expect(named(checks, "existing:password").notes).toContain(
      'Left out when nobody could sign up that way before the change: the promise "closed" says sign-up is closed.',
    );
    expect(named(checks, "profile:password").notes.join(" ")).not.toContain("closed");
  });

  it("tries every way there might be where a promise says that nobody new signs up", async () => {
    const closed = { name: "closed", who: "new", does: "sign_up", ends: "refused" };
    const before = await configuration({ calls: true });
    const change = await configuration({ calls: true, promises: [closed] });

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(ids(checks)).toEqual(expect.arrayContaining(["signup:password", "signup:passkey"]));
    expect(named(checks, "promise:closed").notes).toContain(
      "Read from what these checks' walks came to: signup:password, signup:passkey.",
    );
    // Tried for the promise alone, so it is not one the change has to answer for.
    expect(named(checks, "signup:passkey").notes.join(" ")).toContain('The promise "closed"');
    expect(named(checks, "signup:password").notes.join(" ")).not.toContain('"closed"');
  });

  it("tries them for any promise about everybody new, and says when they are left out", async () => {
    const promises = [{ name: "all-in", who: "new", enrolls: "password" }];

    const checks = await listChecks({
      configDir: await configuration({ calls: true, promises }),
    });

    expect(named(checks, "signup:passkey").notes.join(" ")).toContain(
      "Left out when nobody new gets in that way",
    );
    expect(named(checks, "signup:password").notes.join(" ")).not.toContain("Left out");
    expect(named(checks, "promise:all-in").notes).toContain(
      "Read from what these checks' walks came to: signup:password, signup:passkey.",
    );
  });

  it("lists whom a promise is about under a schema the change adds", async () => {
    const partner = {
      objectType: "partner",
      properties: { email: { type: "string", format: "email" } },
      "x-identifier": "email",
      "x-auth-methods": { passkey: { enabled: true } },
    };
    const listed = async (promises: unknown[], revert = false) => {
      const before = await configuration({ calls: true, promises });
      const change = await configuration({ calls: true, promises });
      await writeFile(
        join(change, ".zitadel", "schemas", "z-partner.json"),
        JSON.stringify(partner),
      );
      return listChecks({ configDir: change, baselineDir: before, revert });
    };
    const holders = { name: "holders", who: "password", ends: "signed_in" };
    const back = { ...holders, name: "back", after: "revert" };

    const checks = await listed([holders], true);
    const added = named(checks, "profile:partner:password");
    expect(added.title).toBe('Someone of "partner" who holds only a password can sign in');
    expect(added.notes.join(" ")).toContain("The change adds their user schema");
    expect(added.notes.join(" ")).not.toContain("before the change,");
    expect(named(checks, "promise:holders").notes).toContain(
      "Read from what these checks' walks came to: profile:password, profile:partner:password.",
    );
    expect(ids(checks)).not.toContain("revert:profile:partner:password");

    expect(ids(await listed([back], true))).toContain("revert:profile:partner:password");
    expect(ids(await listed([]))).not.toContain("profile:partner:password");
  });

  it("does not let a promise the change adds turn a derived check around", async () => {
    const before = await configuration();
    const change = await configuration({
      promises: [{ name: "closed", who: "new", does: "sign_up", ends: "refused" }],
    });

    const checks = await listChecks({ configDir: change, baselineDir: before });

    expect(named(checks, "signup:password").notes.join(" ")).not.toContain('"closed"');
  });

  it("holds an app's own login to what the app shows, and says so of its pages", async () => {
    const dir = await configuration({
      mfa: true,
      connections: { google: {} },
      promises: [
        { name: "google-fills", who: "new", with: "google", from_provider: ["first_name"] },
      ],
      app: { command: "npm start", sign_in: "/in", sign_up: "/up", account: "/me" },
    });

    const checks = await listChecks({ configDir: dir });

    expect(ids(checks)).toContain("profile:password+passkey");
    expect(named(checks, "signup:password").asserts[0]).toBe(
      "They get in: /me shows their email address, and Zitadel has a session for them, proven with a password.",
    );
    expect(named(checks, "mfa").asserts[0]).toContain("opens /me on every page they come to");
    expect(JSON.stringify(checks)).not.toMatch(/\bstep\b/);
  });

  it("lists what the sign-in calls are checked for when no flow is stored", async () => {
    const dir = await configuration({ mfa: true });
    await rm(join(dir, ".zitadel", "flows"), { recursive: true });

    const checks = await listChecks({ configDir: dir });

    expect(checks).toEqual(await listChecks({ configDir: dir, login: "calls" }));
    expect(ids(checks)).toEqual(expect.arrayContaining(["profile:passkey", "mfa"]));
    expect(named(checks, "mfa")).toMatchObject({
      title: "Nobody gets in on one factor when MFA is on (tries the first one again)",
      asserts: [expect.stringContaining("by proving the first one again")],
    });
    expect(JSON.stringify(checks)).not.toMatch(/\bstep\b|skip link/);
  });

  it("names the configuration a file that cannot be read belongs to", async () => {
    const before = await configuration();
    await writeFile(join(before, ".zitadel", "checks.json"), "{");
    const change = await configuration();

    const refusal = await listChecks({ configDir: change, baselineDir: before }).catch(
      (error: unknown) => error,
    );

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({ file: ".zitadel/checks.json", side: "baseline" });
  });
});
