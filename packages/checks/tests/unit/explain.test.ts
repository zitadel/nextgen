import { describe, expect, it } from "vitest";

import {
  explainApply,
  explainFinding,
  explainFloor,
  explainNobodyBefore,
  explainNobodyToSeed,
  explainPromiseBreak,
  explainPromiseUnread,
  explainRemoval,
  explainRevertedConnection,
  explainStaleAccept,
  explainWalk,
  together,
  WALK_SHAPES,
  type Places,
  type WalkFailure,
} from "../../src/explain";
import type { StuckStep } from "../../src/journey";
import { MFA_REFUSAL } from "../../src/rules";

const flow = ".zitadel/flows/default-login.json";

const places: Places = {
  flows: new Map(
    ["identifier", "password", "passkey", "register", "register-sso"].map((step) => [step, flow]),
  ),
  connections: new Map([["google", ".zitadel/connections/google.json"]]),
  schema: ".zitadel/schemas/default-human-user.json",
};

const stuck = (more: Partial<StuckStep> & Pick<StuckStep, "step" | "why">): StuckStep => ({
  fields: [],
  offers: [],
  lacks: [],
  ...more,
});

const walk = (more: Partial<WalkFailure>): WalkFailure => ({
  stopped: "stuck",
  failure: "the walk's own words",
  signedIn: false,
  required: [],
  places,
  ...more,
});

const google = { slug: "google", configured: true, supplies: ["email"] };

/** One walk per row of the table, as the scenarios produce them. */
const shapes: Record<string, WalkFailure> = {
  "sign-up is closed": walk({ stopped: "refused", closed: "register" }),
  "sign-in is closed": walk({ stopped: "refused", closed: "login" }),
  "the walk broke": walk({ stopped: "broken", failure: "the google callback answered 500" }),
  "got in without the provider": walk({ signedIn: true, provider: google }),
  "the provider is gone": walk({
    provider: { ...google, configured: false },
    stuck: stuck({
      step: "password",
      why: "provider",
      fields: ["x-auth-methods#password"],
      lacks: ["password"],
    }),
  }),
  "the provider is not offered": walk({
    provider: google,
    stuck: stuck({ step: "password", why: "provider", fields: ["x-auth-methods#password"] }),
  }),
  "a passkey is required and cannot be created": walk({
    stopped: "refused",
    stuck: stuck({
      step: "passkey",
      why: "refused",
      offers: [
        { name: "passkey", kind: "passkey" },
        { name: "skip", kind: "navigate" },
      ],
      lacks: ["passkey"],
      error: MFA_REFUSAL,
    }),
  }),
  "the flow ends without a second factor": walk({
    stopped: "refused",
    stuck: stuck({ step: "password", why: "refused", error: MFA_REFUSAL }),
  }),
  "the provider's user cannot be created": walk({
    stopped: "refused",
    provider: google,
    required: ["email", "terms_accepted"],
    stuck: stuck({
      step: "register-sso",
      why: "refused",
      fields: ["email"],
      error: "error.sso_user_cannot_be_created",
    }),
  }),
  "the connection does not create users": walk({
    stopped: "refused",
    provider: google,
    stuck: stuck({ step: "identifier", why: "refused", error: "error.sso_creation_disabled" }),
  }),
  "the provider's user has no account and the step sends them nowhere": walk({
    stopped: "refused",
    provider: google,
    stuck: stuck({ step: "identifier", why: "refused", error: "error.sso_user_not_found" }),
  }),
  "the account is not found": walk({
    stopped: "refused",
    stuck: stuck({ step: "identifier", why: "refused", error: "error.user_not_found" }),
  }),
  "a step refused what the person did": walk({
    stopped: "refused",
    stuck: stuck({ step: "register", why: "refused", error: "error.email_invalid" }),
  }),
  "a step asks for a password the person does not have": walk({
    stuck: stuck({
      step: "password",
      why: "nothing",
      fields: ["x-auth-methods#password"],
      offers: [{ name: "submit", kind: "submit" }],
      lacks: ["password"],
    }),
  }),
  "a step takes only a passkey the person does not have": walk({
    stuck: stuck({
      step: "passkey",
      why: "nothing",
      offers: [{ name: "passkey", kind: "passkey" }],
      lacks: ["passkey"],
    }),
  }),
};

describe("explainWalk", () => {
  it("has a walk for every row of the table, and each lands on its own row", () => {
    expect(Object.keys(shapes)).toEqual([...WALK_SHAPES]);
    for (const [shape, failure] of Object.entries(shapes)) {
      expect(explainWalk(failure).shape).toBe(shape);
    }
  });

  it("says what a returning user without a passkey is missing, and where to add it", () => {
    const { explanation, suggestedFix } = explainWalk(
      shapes["a passkey is required and cannot be created"] as WalkFailure,
    );
    expect(explanation).toBe(
      `Step "passkey" asks for a passkey. This person has none, and the step offers no way to create one. MFA is on, so the server refuses to finish the sign-in without it (${MFA_REFUSAL}).`,
    );
    expect(suggestedFix).toBe(
      `Add an action of kind "passkey_register" to step "passkey" in ${flow}, with a transition for it, so that someone without a passkey can create one there.`,
    );
  });

  it("does not blame the missing passkey on a step that lets people create one", () => {
    const failure = walk({
      stopped: "refused",
      stuck: stuck({
        step: "passkey",
        why: "refused",
        offers: [{ name: "passkey_register", kind: "passkey_register" }],
        lacks: ["passkey"],
        error: MFA_REFUSAL,
      }),
    });
    expect(explainWalk(failure).shape).toBe("the flow ends without a second factor");
  });

  it("names the property a provider sign-up is missing, and both places it can come from", () => {
    const { explanation, suggestedFix } = explainWalk(
      shapes["the provider's user cannot be created"] as WalkFailure,
    );
    expect(explanation).toContain('the schema requires "terms_accepted"');
    expect(explanation).not.toContain('"email"');
    expect(suggestedFix).toBe(
      `Add "terms_accepted" to "fields" of step "register-sso" in ${flow}, or map a claim that google sends to it under "claim_mapping" in .zitadel/connections/google.json.`,
    );
  });

  it("does not guess a missing property when the step and the provider cover them all", () => {
    const failure = shapes["the provider's user cannot be created"] as WalkFailure;
    const { explanation } = explainWalk({ ...failure, required: ["email"] });
    expect(explanation).toContain("a required property is still missing, or the schema rejects");
  });

  it("tells a removed connection from one no step offers", () => {
    const gone = explainWalk(shapes["the provider is gone"] as WalkFailure);
    expect(gone.explanation).toContain("This configuration has no google connection");
    expect(gone.explanation).toContain('when step "password" asks for a password');
    expect(gone.suggestedFix).toBe(
      "Keep .zitadel/connections/google.json until these people have another way in.",
    );
    const hidden = explainWalk(shapes["the provider is not offered"] as WalkFailure);
    expect(hidden.suggestedFix).toBe(
      `Add "google" to "sso_providers" of a step that comes before "password" in ${flow}.`,
    );
  });

  it("offers the promise that closes sign-up for good, and the way to open it again", () => {
    const { suggestedFix } = explainWalk(shapes["sign-up is closed"] as WalkFailure);
    expect(suggestedFix).toContain('"ends": "refused"');
    expect(suggestedFix).toContain(`put the "register" entry back under "purposes" in ${flow}`);
  });

  it("suggests a passkey only on a step that does not offer one yet", () => {
    const failure = shapes["a step asks for a password the person does not have"] as WalkFailure;
    expect(explainWalk(failure).suggestedFix).toContain('an action of kind "passkey"');
    const offered = explainWalk({
      ...failure,
      stuck: stuck({
        step: "password",
        why: "nothing",
        offers: [{ name: "passkey", kind: "passkey" }],
        lacks: ["password"],
      }),
    });
    expect(offered.suggestedFix).toBeUndefined();
  });

  it("keeps the walk's own words, as a sentence, for a shape it does not know", () => {
    const failure = walk({
      failure: 'the only way on led to "register", which is for register, not login',
      stuck: stuck({ step: "register", why: "left" }),
    });
    expect(explainWalk(failure)).toEqual({
      explanation: 'The only way on led to "register", which is for register, not login.',
    });
  });

  it("names the flows folder when the step is not one of the configuration's", () => {
    const elsewhere: Places = {
      flows: new Map([
        ["identifier", ".zitadel/flows/a.json"],
        ["start", ".zitadel/flows/b.json"],
      ]),
      connections: new Map(),
    };
    const { suggestedFix } = explainWalk(walk({ closed: "login", places: elsewhere }));
    expect(suggestedFix).toContain("in the flow under .zitadel/flows/");
  });
});

describe("explainFinding", () => {
  const claim = {
    kind: "claim",
    property: "first_name",
    claim: "first_name",
    provider: "google",
    providerName: "google",
    filled: true,
  } as const;

  it("lists the claims a provider does send when a mapping names one it does not", () => {
    const explained = explainFinding(
      { ...claim, why: "never", sends: ["email", "given_name"], askedOn: "register-sso" },
      places,
    );
    expect(explained.explanation).toBe(
      '"first_name" is mapped to the claim "first_name", which google does not send, so google never fills it and the person has to type it on step "register-sso".',
    );
    expect(explained.suggestedFix).toBe(
      'In .zitadel/connections/google.json, map "first_name" to a claim google sends: email, given_name.',
    );
  });

  it("says a property stays empty when nobody types it either", () => {
    const explained = explainFinding({ ...claim, why: "never", filled: false }, places);
    expect(explained.explanation).toContain("so google never fills it and it stays empty.");
  });

  it("points at the scope when the provider sends the claim only for one", () => {
    const explained = explainFinding(
      { ...claim, property: "email", claim: "email", why: "scope", scope: "email" },
      places,
    );
    expect(explained.explanation).toContain('only for the "email" scope');
    expect(explained.suggestedFix).toBe(
      'Add "email" to "oidc.scopes" in .zitadel/connections/google.json.',
    );
  });

  it("suggests nothing for a claim that was sent and still did not land", () => {
    const explained = explainFinding({ ...claim, why: "differs" }, places);
    expect(explained.explanation).toContain("ended up with another value");
    expect(explained.suggestedFix).toBeUndefined();
  });

  it("names the schema a required property is missing from", () => {
    const explained = explainFinding(
      { kind: "missing_property", property: "nickname", provider: "google" },
      places,
    );
    expect(explained.explanation).toBe(
      'The new user has no "nickname", which .zitadel/schemas/default-human-user.json requires: no step of sign-up asks for it and google does not supply it.',
    );
    expect(explained.suggestedFix).toContain('take it out of "required"');
  });

  it("explains a session that is not the one the person came for", () => {
    expect(explainFinding({ kind: "other_account" }, places).explanation).toContain(
      "another account",
    );
    expect(
      explainFinding(
        { kind: "other_way", meant: ["password", "passkey"], methods: ["sso"] },
        places,
      ).explanation,
    ).toBe(
      "The person was meant to get in with a password or a passkey, and the session was made with sso instead.",
    );
    expect(
      explainFinding({ kind: "one_factor", methods: ["password"] }, places).explanation,
    ).toContain("holds only password");
  });
});

describe("together", () => {
  it("reads several findings as one, saying each thing once", () => {
    expect(
      together([
        { explanation: "One.", suggestedFix: "Fix one." },
        { explanation: "Two." },
        { explanation: "One.", suggestedFix: "Fix one." },
      ]),
    ).toEqual({ explanation: "One. Two.", suggestedFix: "Fix one." });
  });

  it("has nothing to say of no finding, and suggests nothing where no part does", () => {
    expect(together([])).toBeUndefined();
    expect(together([{ explanation: "One." }])).toEqual({ explanation: "One." });
  });
});

describe("what is explained without a walk", () => {
  it("passes on what the server said when it refused a configuration", () => {
    const change = explainApply("change", "release: invalid idp google: oidc.issuer is fixed");
    expect(change.explanation).toBe(
      "The server refused the change, so nothing could be checked on it. It said: release: invalid idp google: oidc.issuer is fixed.",
    );
    expect(change.suggestedFix).toBeUndefined();
    expect(explainApply("before", "no").suggestedFix).toBe(
      "Compare with a baseline the server accepts.",
    );
    expect(explainApply("revert", "no").explanation).toContain(
      "a revert of this change would fail",
    );
  });

  it("gives what the deploy suggests as the fix for a change the server refused", () => {
    const suggested = "Add a schema or a flow under .zitadel/";
    expect(
      explainApply("change", "There is nothing in .zitadel/ to deploy", suggested).suggestedFix,
    ).toBe("Add a schema or a flow under .zitadel/.");
    expect(explainApply("before", "no", suggested).suggestedFix).toBe(
      "Compare with a baseline the server accepts.",
    );
    expect(explainApply("revert", "no", suggested).suggestedFix).toBeUndefined();
  });

  it("says what a removal costs and how to keep it", () => {
    expect(explainRemoval({ id: "mfa-off" }).suggestedFix).toBe(
      'Keep "mfa_enabled" set to true in .zitadel/policies/authentication.json.',
    );
    expect(
      explainRemoval({ id: "connection-off:google", connection: "google" }).explanation,
    ).toContain("removes the google connection");
  });

  it("says why nobody from before the change could be tried with", () => {
    const explained = explainNobodyBefore("with google", "stuck at step");
    expect(explained.explanation).toContain("Nobody could sign up with google");
    expect(explained.explanation).toContain("It says nothing about the people");
    expect(explained.suggestedFix).toContain('"ends": "refused"');
    expect(explainNobodyToSeed("only a passkey", undefined).explanation).toContain(
      "(no reason given)",
    );
  });

  it("tells a skipped second factor from a floor it could not test", () => {
    const skipped = explainFloor({
      status: "failed",
      methods: ["password"],
      skippedAt: "passkey",
      places,
    });
    expect(skipped.explanation).toContain('took the skip link on step "passkey"');
    expect(skipped.suggestedFix).toContain(`Take the skip action off step "passkey" in ${flow}`);
    const never = explainFloor({ status: "failed", methods: ["password"], places });
    expect(never.explanation).toContain("no step asked for a second factor");
    const unknown = explainFloor({
      status: "unverified",
      methods: [],
      failure: "sign-up is closed",
      places,
    });
    expect(unknown.explanation).toContain(
      "before any skip link could be tried (sign-up is closed)",
    );
  });

  it("explains an accept that covers nothing, and a connection a revert takes away", () => {
    expect(explainStaleAccept("mfa-off").suggestedFix).toBe('Drop the accept for "mfa-off".');
    const reverted = explainRevertedConnection("entra");
    expect(reverted.explanation).toContain("A revert takes the entra connection away again");
    expect(reverted.suggestedFix).toBeUndefined();
  });
});

describe("explainPromiseBreak", () => {
  it("says how each kind of promise is broken", () => {
    expect(explainPromiseBreak({ kind: "got_in", session: "password" }, places).explanation).toBe(
      "The promise says this must end in a refusal, and the person got in (signed in with password).",
    );
    expect(
      explainPromiseBreak(
        { kind: "not_enrolled", credential: "passkey", session: "password" },
        places,
      ).suggestedFix,
    ).toContain('an action of kind "passkey_register"');
    expect(
      explainPromiseBreak(
        {
          kind: "not_from_provider",
          property: "first_name",
          askedOn: "register-sso",
          connection: "google",
        },
        places,
      ),
    ).toEqual({
      explanation:
        '"first_name" did not come from the provider: the person had to type it on step "register-sso".',
      suggestedFix:
        'Map a claim the provider sends to "first_name" under "claim_mapping" in .zitadel/connections/google.json.',
    });
    expect(
      explainPromiseBreak(
        {
          kind: "factors",
          got: "one factor type",
          wanted: "two factor types",
          session: "password",
        },
        places,
      ).explanation,
    ).toBe(
      "The sign-in ended on one factor type (password), and the promise asks for two factor types.",
    );
    expect(explainPromiseBreak({ kind: "mfa_off" }, places).suggestedFix).toContain("mfa_enabled");
    expect(
      explainPromiseBreak(
        { kind: "nobody", why: "nobody signed up with google in this run" },
        places,
      ).explanation,
    ).toBe(
      "Nobody signed up with google in this run. The promise says these people get in, so it is not kept.",
    );
  });

  it("says why a promise could not be read", () => {
    expect(explainPromiseUnread({ kind: "needs_revert" }).suggestedFix).toBe(
      "Run the checks with the revert option on.",
    );
    expect(explainPromiseUnread({ kind: "nobody_got_in" }).suggestedFix).toBeUndefined();
    expect(explainPromiseUnread({ kind: "unknown", reason: "mfa: not verified" }).explanation).toBe(
      "The promise could not be read: mfa: not verified.",
    );
  });
});
