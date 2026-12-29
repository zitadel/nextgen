import { describe, expect, it } from "vitest";

import {
  factorTypes,
  acceptedBy,
  judgeClaim,
  judgeSkipAttempt,
  MFA_REFUSAL,
  removals,
  runVerdict,
  type Removable,
  type Removal,
  type SessionFactor,
} from "../../src/rules";

const identifier: SessionFactor = { method: "identifier" };
const password: SessionFactor = { method: "password" };
const sso: SessionFactor = { method: "sso" };
const passkey: SessionFactor = { method: "passkey", userVerified: true };

describe("factorTypes", () => {
  it("counts knowledge and possession the way the server does", () => {
    expect(factorTypes([identifier])).toBe(0);
    expect(factorTypes([identifier, sso])).toBe(0);
    expect(factorTypes([identifier, password])).toBe(1);
    expect(factorTypes([identifier, password, sso])).toBe(1);
    expect(factorTypes([identifier, { method: "passkey", userVerified: false }])).toBe(1);
    expect(factorTypes([identifier, passkey])).toBe(2);
    expect(factorTypes([identifier, password, passkey])).toBe(2);
  });
});

describe("runVerdict", () => {
  it("passes only when every check passed or was accepted", () => {
    expect(runVerdict([])).toBe("passed");
    expect(runVerdict(["passed", "passed"])).toBe("passed");
    expect(runVerdict(["passed", "accepted"])).toBe("passed");
  });

  it("is not a pass while a check could not be verified", () => {
    expect(runVerdict(["passed", "unverified", "accepted"])).toBe("unverified");
  });

  it("fails when any check failed, whatever else could not be verified", () => {
    expect(runVerdict(["passed", "unverified", "failed"])).toBe("failed");
  });
});

describe("judgeSkipAttempt", () => {
  it("fails when the skip link led to a session on one factor", () => {
    const verdict = judgeSkipAttempt({
      ok: true,
      factors: [identifier, password],
      skippedAt: "passkey",
    });
    expect(verdict).toEqual({ status: "failed", reason: "signed in with only password" });
  });

  it("passes when the server refused the person after the skip for not meeting the policy", () => {
    const verdict = judgeSkipAttempt({
      ok: false,
      factors: [],
      skippedAt: "passkey",
      refusal: { step: "passkey", error: MFA_REFUSAL },
    });
    expect(verdict.status).toBe("passed");
    expect(verdict.note).toContain("error.unmet_authentication_requirements");
  });

  it("does not take another refusal after the skip for MFA holding", () => {
    // The step after the skip rejected a field: the sign-in stopped, and
    // nothing shows the server would have refused a session on one factor.
    const verdict = judgeSkipAttempt({
      ok: false,
      factors: [],
      skippedAt: "passkey",
      refusal: { step: "profile", error: "error.field_format" },
      failure: 'stuck at step "profile": error.field_format',
    });
    expect(verdict.status).toBe("unverified");
    expect(verdict.reason).toContain("not the MFA refusal");
    expect(verdict.reason).toContain("error.field_format");
  });

  it("passes when no step offers a way around and two factor types were shown", () => {
    const verdict = judgeSkipAttempt({ ok: true, factors: [identifier, password, passkey] });
    expect(verdict.status).toBe("passed");
    expect(verdict.note).toContain("no step offers a way around");
  });

  it("passes when no step offers a way around and the server refuses a session on one factor", () => {
    const verdict = judgeSkipAttempt({
      ok: false,
      factors: [],
      refusal: { step: "password", error: MFA_REFUSAL },
    });
    expect(verdict.status).toBe("passed");
    expect(verdict.note).toContain("no step offers a way around");
  });

  it("passes when an app keeps the person out after the skip, in its own words", () => {
    const { status, note } = judgeSkipAttempt({
      ok: false,
      factors: [],
      skippedAt: "One more step (/passkey)",
      turnedAway: true,
      failure: "stuck at the same page",
    });
    expect(status).toBe("passed");
    expect(note).toContain('took the skip link on "One more step (/passkey)" and did not get in');
  });

  it("says how somebody tried to get around it where there is no skip link", () => {
    const { status, note } = judgeSkipAttempt({
      ok: false,
      factors: [],
      skippedAt: "second factor",
      skipped: "gave the first factor again",
      turnedAway: true,
      failure: "the server gives no session for the first factor alone",
    });
    expect(status).toBe("passed");
    expect(note).toContain("gave the first factor again and did not get in");
  });

  it("fails when an app lets the person in, whatever Zitadel says", () => {
    expect(
      judgeSkipAttempt({
        ok: false,
        factors: [],
        signedIn: true,
        failure: '"/account" shows them as signed in',
      }),
    ).toEqual({ status: "failed", reason: '"/account" shows them as signed in' });
  });

  it("is unverified, never passed, on a sign-in that stopped before the skip", () => {
    const broken = judgeSkipAttempt({
      ok: false,
      factors: [],
      failure: "fetch failed",
    });
    expect(broken.status).toBe("unverified");
    expect(broken.reason).toContain("fetch failed");
    // Refused, but before any skip link was taken: the bypass was never tried.
    const early = judgeSkipAttempt({
      ok: false,
      factors: [],
      refusal: { step: "register", error: "error.invalid_field" },
      failure: 'stuck at step "register": error.invalid_field',
    });
    expect(early.status).toBe("unverified");
  });
});

describe("judgeClaim", () => {
  const mapping = { property: "nickname", claim: "nick_name", provider: "google" };

  it("passes when the stored value is the one the provider sent", () => {
    expect(judgeClaim({ ...mapping, sent: "ada", stored: "ada" })).toEqual({
      ok: true,
      line: "nickname ← claim nick_name ✓",
    });
  });

  it("passes an object whose keys come back in another order, and no list that does", () => {
    const sent = { street: "Main St 1", geo: { lat: 47, lng: 8 } };
    const stored = { geo: { lng: 8, lat: 47 }, street: "Main St 1" };
    expect(judgeClaim({ ...mapping, sent, stored }).ok).toBe(true);
    expect(judgeClaim({ ...mapping, sent, stored: { ...stored, more: 1 } }).ok).toBe(false);
    expect(judgeClaim({ ...mapping, sent: ["a", "b"], stored: ["b", "a"] }).ok).toBe(false);
  });

  it("fails a claim the provider never sends, even when nothing is stored", () => {
    const verdict = judgeClaim({ ...mapping, sent: undefined, stored: undefined });
    expect(verdict.ok).toBe(false);
    expect(verdict.line).toContain("which google does not send, so it is never filled");
  });

  it("says where the person had to type a value the provider should have sent", () => {
    const verdict = judgeClaim({
      ...mapping,
      sent: undefined,
      stored: "typed",
      askedOn: 'step "register-sso"',
    });
    expect(verdict.ok).toBe(false);
    expect(verdict.line).toContain('the person had to type it on step "register-sso"');
  });

  it("fails when another value was stored", () => {
    expect(judgeClaim({ ...mapping, sent: "ada", stored: "typed" }).ok).toBe(false);
  });
});

const nothing = { mfa: false, connections: [], others: [], schemas: new Set<string>() };
const facts = (more: Partial<Removable>): Removable => ({ ...nothing, ...more });
const partners = { userType: "partner", methods: { password: true, passkey: false } };
const named = (removed: readonly Removal[]) => removed.map((removal) => removal.id);
const through = (...slugs: string[]) => ({ connections: slugs.map((slug) => ({ slug })) });

describe("removals", () => {
  it("names MFA when the change turns it off, and nothing otherwise", () => {
    const on = facts({ mfa: true });
    const off = facts({ mfa: false });
    expect(named(removals(on, off))).toEqual(["mfa-off"]);
    expect(removals(off, off)).toEqual([]);
    expect(removals(off, on)).toEqual([]);
    expect(removals(on, on)).toEqual([]);
  });

  it("names a connection the change removes, and not one it adds", () => {
    const google = facts(through("google"));
    expect(named(removals(google, facts({})))).toEqual(["connection-off:google"]);
    expect(removals(facts({}), google)).toEqual([]);
  });

  it("names a schema the change removes, new people's own or another one", () => {
    const both = facts({
      userType: "customer",
      others: [partners],
      schemas: new Set(["customer", "partner", "machine"]),
    });
    const kept = (...schemas: string[]) => facts({ schemas: new Set(schemas) });

    expect(removals(both, kept("customer", "partner"))).toEqual([]);
    expect(named(removals(both, kept("customer")))).toEqual(["schema-off:partner"]);
    expect(named(removals(both, kept("vendor")))).toEqual([
      "schema-off:customer",
      "schema-off:partner",
    ]);
  });

  it("does not name a schema nobody could sign in with any more", () => {
    const retired = { ...partners, methods: { password: false, passkey: false } };
    const before = facts({ others: [retired], schemas: new Set(["partner"]) });
    expect(removals(before, facts({}))).toEqual([]);
  });
});

describe("acceptedBy", () => {
  const removed = (before: Partial<Removable>) => removals(facts(before), facts({}));

  it("names the accept that covers a check", () => {
    expect(acceptedBy("signup:password", ["signup:password"], [])).toBe("signup:password");
    expect(acceptedBy("signup:password", ["signup:google"], [])).toBeUndefined();
  });

  it("lets a removed connection cover the people who used it, and nothing else", () => {
    const google = removed(through("google"));
    const accept = ["connection-off:google"];
    expect(acceptedBy("existing:google", accept, google)).toBe("connection-off:google");
    expect(acceptedBy("signup:google", accept, google)).toBeUndefined();
    expect(acceptedBy("existing:password", accept, google)).toBeUndefined();
  });

  it("does not let a stale connection-off hide a lockout when the connection is still there", () => {
    expect(acceptedBy("existing:google", ["connection-off:google"], [])).toBeUndefined();
  });

  it("keeps a connection called password apart from the people with a password", () => {
    const connection = removed(through("password"));
    const accept = ["connection-off:password"];
    expect(acceptedBy("existing:connection:password", accept, connection)).toBe(
      "connection-off:password",
    );
    expect(acceptedBy("existing:password", accept, connection)).toBeUndefined();
  });

  it("lets a removed schema cover its own people, and nobody else's", () => {
    const schemas = removed({
      userType: "customer",
      others: [partners],
      schemas: new Set(["customer", "partner"]),
    });
    const partner = ["schema-off:partner"];
    expect(acceptedBy("profile:partner:password", partner, schemas)).toBe("schema-off:partner");
    expect(acceptedBy("profile:password", partner, schemas)).toBeUndefined();
    expect(acceptedBy("existing:password", partner, schemas)).toBeUndefined();

    const customer = ["schema-off:customer"];
    expect(acceptedBy("profile:password", customer, schemas)).toBe("schema-off:customer");
    expect(acceptedBy("existing:google", customer, schemas)).toBe("schema-off:customer");
    expect(acceptedBy("profile:partner:password", customer, schemas)).toBeUndefined();
    expect(acceptedBy("signup:password", customer, schemas)).toBeUndefined();
  });
});
