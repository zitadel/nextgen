import { describe, expect, it } from "vitest";

import {
  factorTypes,
  acceptedBy,
  judgeClaim,
  judgeRequirement,
  judgeSkipAttempt,
  MFA_REFUSAL,
  removals,
  runVerdict,
  type SessionFactor,
} from "../../../src/outcomes/rules";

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
      askedOn: "register-sso",
    });
    expect(verdict.ok).toBe(false);
    expect(verdict.line).toContain('the person had to type it on step "register-sso"');
  });

  it("fails when another value was stored", () => {
    expect(judgeClaim({ ...mapping, sent: "ada", stored: "typed" }).ok).toBe(false);
  });
});

const none = { connections: [] };
const google = { connections: [{ slug: "google" }] };

describe("removals", () => {
  it("names MFA when the change turns it off, and nothing otherwise", () => {
    expect(
      removals({ mfa: true, ...none }, { mfa: false, ...none }).map((removal) => removal.id),
    ).toEqual(["mfa-off"]);
    expect(removals({ mfa: false, ...none }, { mfa: false, ...none })).toEqual([]);
    expect(removals({ mfa: false, ...none }, { mfa: true, ...none })).toEqual([]);
    expect(removals({ mfa: true, ...none }, { mfa: true, ...none })).toEqual([]);
  });

  it("names a connection the change removes, and not one it adds", () => {
    expect(
      removals({ mfa: false, ...google }, { mfa: false, ...none }).map((removal) => removal.id),
    ).toEqual(["connection-off:google"]);
    expect(removals({ mfa: false, ...none }, { mfa: false, ...google })).toEqual([]);
  });
});

describe("acceptedBy", () => {
  const none = new Set<string>();
  const googleRemoved = new Set(["connection-off:google"]);

  it("names the accept that covers a check", () => {
    expect(acceptedBy("signup:password", ["signup:password"], none)).toBe("signup:password");
    expect(acceptedBy("signup:password", ["signup:google"], none)).toBeUndefined();
  });

  it("lets a removed connection cover the people who used it, and nothing else", () => {
    expect(acceptedBy("existing:google", ["connection-off:google"], googleRemoved)).toBe(
      "connection-off:google",
    );
    expect(acceptedBy("signup:google", ["connection-off:google"], googleRemoved)).toBeUndefined();
    expect(
      acceptedBy("existing:password", ["connection-off:google"], googleRemoved),
    ).toBeUndefined();
  });

  it("does not let a stale connection-off hide a lockout when the connection is still there", () => {
    expect(acceptedBy("existing:google", ["connection-off:google"], none)).toBeUndefined();
  });
});

describe("judgeRequirement", () => {
  const ran = { baseline: true, revert: true, known: ["signup:password"] };
  const result = (status: "passed" | "failed" | "unverified" | "accepted") => ({
    status,
    title: "T",
    reason: status === "passed" ? undefined : "x",
  });

  it("fails a declared check that did not run, naming the ones that did", () => {
    const verdict = judgeRequirement({ ...ran, id: "signup:gogle" });
    expect(verdict.status).toBe("failed");
    expect(verdict.reason).toContain("signup:password");
  });

  it("follows the check it names", () => {
    expect(judgeRequirement({ ...ran, id: "mfa", result: result("passed") }).status).toBe("passed");
    expect(judgeRequirement({ ...ran, id: "mfa", result: result("failed") }).status).toBe("failed");
  });

  it("never counts a promise as kept when the run lacks what checking it needs", () => {
    const noBaseline = judgeRequirement({ ...ran, baseline: false, id: "existing:password" });
    expect(noBaseline.status).toBe("unverified");
    expect(noBaseline.reason).toContain("--baseline");
    const noRevert = judgeRequirement({ ...ran, revert: false, id: "revert:new:password" });
    expect(noRevert.status).toBe("unverified");
    expect(noRevert.reason).toContain("--revert");
  });

  it("leaves a promise unverified when its check could not be verified", () => {
    const verdict = judgeRequirement({
      ...ran,
      id: "existing:google",
      result: { status: "unverified", title: "T", reason: "nobody could sign up" },
    });
    expect(verdict.status).toBe("unverified");
    expect(verdict.reason).toContain("nobody could sign up");
  });

  it("does not count an accepted check as a kept promise", () => {
    const verdict = judgeRequirement({
      ...ran,
      id: "revert:new:entra",
      result: result("accepted"),
    });
    expect(verdict.status).toBe("failed");
  });

  it("refuses ids that are not something people do", () => {
    expect(judgeRequirement({ ...ran, id: "apply:change", result: result("passed") }).status).toBe(
      "failed",
    );
  });
});
