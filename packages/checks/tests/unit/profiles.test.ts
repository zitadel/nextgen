import { describe, expect, it } from "vitest";

import type { ConfigFacts } from "../../src/configuration";
import {
  comparedWithBefore,
  deriveProfiles,
  holders,
  signUpAsks,
  waysIn,
} from "../../src/profiles";

describe("deriveProfiles", () => {
  const keys = (methods: { password: boolean; passkey: boolean; passkeyAlone: boolean }) =>
    deriveProfiles(methods).map((profile) => profile.key);

  it("assumes people with only a password wherever the schema allows passwords", () => {
    expect(keys({ password: true, passkey: false, passkeyAlone: false })).toEqual(["password"]);
  });

  it("adds people with both where a step lets them create a passkey", () => {
    expect(keys({ password: true, passkey: true, passkeyAlone: false })).toEqual([
      "password",
      "password+passkey",
    ]);
  });

  it("adds people with only a passkey where sign-up can end without a password", () => {
    expect(keys({ password: true, passkey: true, passkeyAlone: true })).toEqual([
      "password",
      "password+passkey",
      "passkey",
    ]);
    expect(keys({ password: false, passkey: true, passkeyAlone: true })).toEqual(["passkey"]);
  });

  it("derives nobody where users hold neither", () => {
    expect(keys({ password: false, passkey: false, passkeyAlone: true })).toEqual([]);
  });

  it("says in words what each holds", () => {
    expect(
      deriveProfiles({ password: true, passkey: true, passkeyAlone: true }).map((p) => p.phrase),
    ).toEqual(["only a password", "a password and a passkey", "only a passkey"]);
  });
});

describe("holders", () => {
  const schema = (userType: string, method: "password" | "passkey", others: ConfigFacts[] = []) =>
    ({
      userType,
      methods: {
        password: method === "password",
        passkey: method === "passkey",
        passkeyAlone: true,
      },
      others,
    }) as unknown as ConfigFacts;
  const people = (facts: ConfigFacts, named?: string[]) =>
    holders(facts, named).map(({ profile, facts: { userType } }) => `${userType} ${profile.key}`);

  it("stands for the people of every schema, by what each lets them hold", () => {
    const facts = schema("human", "password", [schema("partner", "passkey")]);

    expect(people(facts)).toEqual(["human password", "partner passkey"]);
  });

  it.each([
    ["first", schema("human", "password", [schema("partner", "passkey")])],
    ["second", schema("partner", "passkey", [schema("human", "password")])],
  ])("adds the people a promise is about to every schema, with its own %s", (_, facts) => {
    expect(people(facts, ["password"]).sort()).toEqual([
      "human password",
      "partner passkey",
      "partner password",
    ]);
  });
});

describe("signUpAsks", () => {
  const submit = { name: "submit", kind: "submit" };
  const createPasskey = { name: "passkey_register", kind: "passkey_register" };
  const password = "x-auth-methods#password";

  it("finds a password where sign-up has people choose one before it offers a passkey", () => {
    expect(
      signUpAsks({
        purposes: { login: "identifier", register: "register" },
        steps: [
          {
            name: "register",
            fields: ["email"],
            actions: [submit, { name: "sign_in", kind: "navigate" }],
            transitions: { submit: { target: "register-password" }, sign_in: { purpose: "login" } },
          },
          {
            name: "register-password",
            fields: [password],
            actions: [submit],
            transitions: { submit: { target: "register-passkey" } },
          },
          { name: "register-passkey", fields: [], actions: [createPasskey] },
        ],
      }),
    ).toEqual({ password: true, alone: false });
  });

  it("finds both where a sign-up step creates a passkey beside the way to a password", () => {
    expect(
      signUpAsks({
        purposes: { register: "register" },
        steps: [
          {
            name: "register",
            fields: ["email"],
            actions: [createPasskey, submit],
            transitions: {
              passkey_register: { target: "done" },
              submit: { target: "register-password" },
            },
          },
          { name: "register-password", fields: [password], actions: [submit] },
        ],
      }),
    ).toEqual({ password: true, alone: true });
  });

  it("follows the steps a person takes, not a provider sign-in or a link out of sign-up", () => {
    const passkeyStep = { name: "passkey", fields: [], actions: [createPasskey] };
    expect(
      signUpAsks({
        purposes: { register: "register" },
        steps: [
          {
            name: "register",
            fields: ["email"],
            actions: [submit, { name: "sign_in", kind: "navigate" }],
            transitions: {
              submit: { target: "register-password" },
              // Reached by signing in with a provider, which is no action of the step.
              sso_authenticated: { target: "passkey" },
              sign_in: { purpose: "login", target: "passkey" },
            },
          },
          { name: "register-password", fields: [password], actions: [submit] },
          passkeyStep,
        ],
      }),
    ).toEqual({ password: true, alone: false });
  });

  it("finds nothing in a flow without sign-up, and does not loop", () => {
    expect(signUpAsks({ purposes: { login: "identifier" }, steps: [] })).toEqual({
      password: false,
      alone: false,
    });
    expect(
      signUpAsks({
        purposes: { register: "a" },
        steps: [
          { name: "a", actions: [submit], transitions: { submit: { target: "b" } } },
          { name: "b", actions: [submit], transitions: { submit: { target: "a" } } },
        ],
      }),
    ).toEqual({ password: false, alone: false });
  });
});

describe("waysIn", () => {
  it("lists the session methods a holder can get in with", () => {
    expect(waysIn({ password: true, passkey: false })).toEqual(["password"]);
    expect(waysIn({ password: true, passkey: true })).toEqual(["password", "passkey"]);
    expect(waysIn({ password: false, passkey: false })).toEqual([]);
  });
});

describe("comparedWithBefore", () => {
  const stuckAtPasskey = {
    signedIn: false,
    stopped: "stuck",
    stuck: { step: "passkey" },
  } as const;
  const lockedOut = {
    status: "failed",
    reason: 'stuck at step "passkey"',
    outcome: stuckAtPasskey,
  } as const;
  const gotIn = { status: "passed" } as const;
  const lockedOutBefore = { ok: false, failure: "same", ...stuckAtPasskey };

  it("leaves a result alone when there is no baseline to compare with", () => {
    expect(comparedWithBefore(lockedOut, undefined)).toBe(lockedOut);
    expect(comparedWithBefore(gotIn, undefined)).toBe(gotIn);
  });

  it("fails when the change locks out someone who got in before it", () => {
    expect(comparedWithBefore(lockedOut, { ok: true })).toMatchObject({
      status: "failed",
      reason: 'could sign in before the change, and now: stuck at step "passkey"',
    });
  });

  it("passes with a warning when the change locks them out where the configuration before it did", () => {
    expect(comparedWithBefore(lockedOut, lockedOutBefore)).toEqual({
      status: "passed",
      lockedOutBefore: true,
      warning:
        'not caused by this change: they could not sign in before it either (stuck at step "passkey")',
    });
  });

  it("fails when the change stops them somewhere else than before", () => {
    const refusedAtPassword = {
      ok: false,
      failure: 'stuck at step "password": wrong password',
      signedIn: false,
      stopped: "refused",
      refusal: { step: "password" },
    } as const;

    const compared = comparedWithBefore(lockedOut, refusedAtPassword);

    expect(compared.status).toBe("failed");
    expect(compared.reason).toContain("the change stops them elsewhere");
    expect(compared.lockedOutBefore).toBeUndefined();
  });

  it("fails when they get in as someone else, whatever happened before", () => {
    const otherAccount = {
      status: "failed",
      reason: "signed in as user_b, not as the account made at sign-up (user_a)",
      outcome: { signedIn: true },
    } as const;

    const brokeBefore = { ok: false, failure: "503", signedIn: false, stopped: "broken" } as const;

    for (const before of [lockedOutBefore, brokeBefore]) {
      const compared = comparedWithBefore(otherAccount, before);

      expect(compared.status).toBe("failed");
      expect(compared.reason).toContain("signed in as user_b");
    }
  });

  it("leaves it unverified when a walk broke on a server error, before or after the change", () => {
    const serverError = {
      status: "failed",
      reason: "flow call failed: 503 Service Unavailable",
      outcome: { signedIn: false, stopped: "broken" },
    } as const;
    const brokeBefore = { ok: false, failure: "503", signedIn: false, stopped: "broken" } as const;

    expect(comparedWithBefore(serverError, brokeBefore).status).toBe("unverified");
    expect(comparedWithBefore(serverError, lockedOutBefore).status).toBe("unverified");
    expect(comparedWithBefore(lockedOut, brokeBefore).status).toBe("unverified");
  });

  it("leaves it unverified when they were turned away for a reason that is not about them", () => {
    // Too many requests at the very step that locks them out now.
    const tooMany = { ...lockedOutBefore, failure: "429", inconclusive: true } as const;
    const tooManyNow = {
      ...lockedOut,
      outcome: { ...lockedOut.outcome, inconclusive: true },
    } as const;

    expect(comparedWithBefore(lockedOut, tooMany).status).toBe("unverified");
    expect(comparedWithBefore(tooManyNow, lockedOutBefore).status).toBe("unverified");
    expect(comparedWithBefore(tooManyNow, tooMany).status).toBe("unverified");
    // Whoever got in before the change does not get in now, whatever the reason.
    expect(comparedWithBefore(tooManyNow, { ok: true }).status).toBe("failed");
  });

  it("notes a lockout the change ends", () => {
    expect(comparedWithBefore(gotIn, { ok: false, failure: "no way in" })).toEqual({
      status: "passed",
      note: "could not sign in before the change (no way in), and can now",
    });
    expect(comparedWithBefore(gotIn, { ok: true })).toBe(gotIn);
  });

  it("never turns a check that could not run into a verdict", () => {
    const unverified = { status: "unverified", reason: "nobody to try it with" } as const;
    expect(comparedWithBefore(unverified, { ok: false })).toBe(unverified);
  });
});
