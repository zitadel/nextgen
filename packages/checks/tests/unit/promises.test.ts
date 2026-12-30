import { describe, expect, it } from "vitest";

import { ConfigurationError, type ConfigFacts } from "../../src/configuration";
import {
  addedHolders,
  declaredPromises,
  describePromise,
  expectedRefusals,
  judgePromise,
  parsePromises,
  promisedProfiles,
  promisesInForce,
  refusedTitle,
  signedUpWith,
  subjectsOf,
  signUpTries,
  type CheckPromise,
  type Outcome,
  type PromiseSubject,
} from "../../src/promises";

const path = "/project/.zitadel/checks.json";
const parse = (promises: unknown) => parsePromises(JSON.stringify({ promises }), path);

/** A walk that got in, the way the check behind it wanted. */
const gotIn = (more: Partial<Outcome> = {}): Outcome => ({
  signedIn: true,
  problems: [],
  methods: ["password"],
  factorTypes: 1,
  enrolled: [],
  asked: {},
  fromProvider: [],
  ...more,
});

/** A walk the server or a step turned away. */
const turnedAway = (stopped: Outcome["stopped"] = "refused"): Outcome => ({
  signedIn: false,
  stopped,
  problems: ['stuck at step "passkey": error.unmet_authentication_requirements'],
  methods: [],
  factorTypes: 0,
  enrolled: [],
  asked: {},
  fromProvider: [],
});

const check = (
  id: string,
  outcome?: Outcome,
  more: Partial<PromiseSubject> = {},
): PromiseSubject => ({
  id,
  title: id,
  status: outcome ? (outcome.problems.length === 0 ? "passed" : "failed") : "unverified",
  outcome,
  ...more,
});

const judge = (promise: CheckPromise, results: PromiseSubject[], revert = false) =>
  judgePromise({ promise, results, revert });

describe("parsePromises", () => {
  it("reads the promises a project makes", () => {
    const promises = parse([
      { name: "no-self-registration", who: "new", does: "sign_up", ends: "refused" },
      { name: "two-factors", who: "everyone", factors: 2 },
    ]);
    expect(promises.map((promise) => promise.name)).toEqual([
      "no-self-registration",
      "two-factors",
    ]);
  });

  it("takes a file without promises as making none", () => {
    expect(parsePromises("{}", path)).toEqual([]);
  });

  it.each([
    ["not JSON", "{", "not valid JSON"],
    ["a list", "[]", "must be an object"],
    ["the old format", '{"require":["mfa"]}', '"require" is not something checks.json holds'],
    ["promises that are not a list", '{"promises":{}}', "must be a list"],
  ])("refuses %s, naming the file", (_, raw, message) => {
    expect(() => parsePromises(raw, path)).toThrow(path);
    expect(() => parsePromises(raw, path)).toThrow(message);
  });

  it.each<[string, unknown, string]>([
    ["a misspelt key", { name: "a", who: "new", end: "refused" }, '"end" is not a key'],
    ["a name that is no id", { name: "No Sign-Up", who: "new", ends: "refused" }, '"name"'],
    ["no who", { name: "a", ends: "refused" }, '"who"'],
    ["an ending it does not know", { name: "a", who: "new", ends: "blocked" }, '"ends"'],
    ["a promise that says nothing", { name: "a", who: "new" }, "says nothing"],
    [
      "a refusal that also describes a sign-in",
      { name: "a", who: "new", ends: "refused", enrolls: "passkey" },
      "has none",
    ],
    [
      "a way in for someone who is not new",
      { name: "a", who: "password", with: "google", ends: "signed_in" },
      '"who": "new"',
    ],
    [
      "a sign-up after a revert",
      { name: "a", who: "new", does: "sign_up", after: "revert", ends: "signed_in" },
      "nobody signs up after a revert",
    ],
    ["three factor types", { name: "a", who: "everyone", factors: 3 }, '"factors"'],
    ["an empty property list", { name: "a", who: "new", from_provider: [] }, '"from_provider"'],
  ])("refuses %s", (_, promise, message) => {
    expect(() => parse([promise])).toThrow(message);
    expect(() => parse([promise])).toThrow("promise 1");
  });

  it("refuses two promises under one name", () => {
    const promise = { name: "a", who: "new", ends: "refused" };
    expect(() => parse([promise, promise])).toThrow('the name "a" is taken');
  });

  it("refuses with the file and what is wrong with it, for whoever tells the developer", () => {
    const refusal = (() => {
      try {
        return parsePromises('{"promises":{}}', path);
      } catch (error) {
        return error;
      }
    })();

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({
      file: path,
      problem: '"promises" must be a list',
      side: "change",
    });
  });
});

describe("declaredPromises", () => {
  const kept: CheckPromise = { name: "kept", who: "password", ends: "signed_in" };
  const dropped: CheckPromise = { name: "dropped", who: "new", ends: "signed_in" };
  const strict: CheckPromise = { name: "floor", who: "everyone", factors: 2 };
  const loose: CheckPromise = { name: "floor", who: "everyone", factors: 1 };

  it("checks the change's promises under their names", () => {
    expect(declaredPromises(undefined, [kept]).map((declared) => declared.id)).toEqual([
      "promise:kept",
    ]);
  });

  it("still checks a promise the change drops, says where it comes from and marks it dropped", () => {
    const declared = declaredPromises([kept, dropped], [kept]);
    expect(declared.map(({ id }) => id)).toEqual(["promise:kept", "promise:dropped"]);
    expect(declared[1]?.origin).toContain("removes this promise");
    expect(declared.map(({ dropped }) => dropped)).toEqual([undefined, true]);
  });

  it("checks a promise the change rewrites in both wordings", () => {
    const declared = declaredPromises([strict], [loose]);
    expect(declared.map(({ id, promise }) => [id, promise.factors])).toEqual([
      ["promise:floor", 1],
      ["promise-before:floor", 2],
    ]);
  });

  it("does not check twice what only changed the order of its keys", () => {
    const reordered = { ends: "signed_in", who: "password", name: "kept" } as CheckPromise;
    expect(declaredPromises([kept], [reordered])).toHaveLength(1);
  });
});

describe("promisesInForce", () => {
  const refusal: CheckPromise = { name: "closed", who: "new", ends: "refused" };

  it("takes the change's promises when there is nothing to compare with", () => {
    expect(promisesInForce(undefined, [refusal])).toEqual([refusal]);
  });

  it("leaves out a promise the change brings along or rewrites", () => {
    expect(promisesInForce([], [refusal])).toEqual([]);
    expect(promisesInForce([{ ...refusal, with: "password" }], [refusal])).toEqual([]);
  });

  it("keeps a promise that was there before the change, as it was", () => {
    expect(promisesInForce([refusal], [refusal])).toEqual([refusal]);
  });
});

describe("promisedProfiles", () => {
  it("names the states promises are about, once each", () => {
    expect(
      promisedProfiles([
        { name: "a", who: "passkey", ends: "signed_in" },
        { name: "b", who: "passkey", factors: 2 },
        { name: "c", who: "google", ends: "signed_in" },
        { name: "d", who: "new", ends: "refused" },
      ]),
    ).toEqual(["passkey"]);
  });
});

describe("subjectsOf", () => {
  const ran = [
    "signup:password",
    "signin:password",
    "signup:google",
    "signin:google",
    "existing:password",
    "existing:google",
    "profile:password",
    "mfa",
    "revert:existing:google",
    "revert:new:google",
    "revert:profile:password",
  ].map((id) => check(id, gotIn()));
  const subjects = (promise: Omit<CheckPromise, "name">) =>
    subjectsOf({ name: "p", ...promise }, ran);

  it("reads a new person against every sign-up, or the one way named", () => {
    expect(subjects({ who: "new", ends: "refused" })).toEqual(["signup:password", "signup:google"]);
    expect(subjects({ who: "new", with: "google", ends: "signed_in" })).toEqual(["signup:google"]);
    expect(subjects({ who: "new", does: "sign_in", ends: "signed_in" })).toEqual([
      "signin:password",
      "signin:google",
    ]);
  });

  it("reads a returning user against the profile that holds what the promise says", () => {
    expect(subjects({ who: "password", ends: "signed_in" })).toEqual(["profile:password"]);
  });

  it("reads it against the people of every user schema", () => {
    const schemas = ["profile:password", "profile:partner:password", "profile:partner:passkey"];
    const checks = [...schemas, ...schemas.map((id) => `revert:${id}`)].map((id) =>
      check(id, gotIn()),
    );
    const held: CheckPromise = { name: "p", who: "password", ends: "signed_in" };
    expect(subjectsOf(held, checks)).toEqual(["profile:password", "profile:partner:password"]);
    expect(subjectsOf({ ...held, after: "revert" }, checks)).toEqual([
      "revert:profile:password",
      "revert:profile:partner:password",
    ]);
  });

  it("tells a connection called password from the password", () => {
    const checks = [
      "signup:password",
      "signup:connection:password",
      "existing:password",
      "existing:connection:password",
      "profile:password",
    ].map((id) => check(id, gotIn()));
    const of = (promise: Omit<CheckPromise, "name">) =>
      subjectsOf({ name: "p", ...promise }, checks);
    expect(of({ who: "new", with: "password", ends: "refused" })).toEqual(["signup:password"]);
    expect(of({ who: "new", with: "connection:password", ends: "refused" })).toEqual([
      "signup:connection:password",
    ]);
    expect(of({ who: "password", ends: "signed_in" })).toEqual(["profile:password"]);
    expect(of({ who: "connection:password", ends: "signed_in" })).toEqual([
      "existing:connection:password",
    ]);
  });

  it("reads a connection against whoever signed up with it before the change", () => {
    expect(subjects({ who: "google", ends: "signed_in" })).toEqual(["existing:google"]);
  });

  it("falls back to whoever signed up under the change, where nobody did before", () => {
    const fresh = [check("signup:entra", gotIn()), check("signin:entra", gotIn())];
    const promise: CheckPromise = { name: "p", who: "entra", ends: "signed_in" };
    expect(subjectsOf(promise, fresh)).toEqual(["signin:entra"]);
    // A check with nobody behind it is no better than none.
    expect(subjectsOf(promise, [check("existing:entra"), ...fresh])).toEqual(["signin:entra"]);
  });

  it("reads everyone against every person the run tried with, and never the floor", () => {
    expect(subjects({ who: "everyone", factors: 2 })).toEqual([
      "signup:password",
      "signin:password",
      "signup:google",
      "signin:google",
      "existing:password",
      "existing:google",
      "profile:password",
    ]);
  });

  it("reads a promise about the way back against the checks after it", () => {
    expect(subjects({ who: "everyone", after: "revert", ends: "signed_in" })).toEqual([
      "revert:existing:google",
      "revert:new:google",
      "revert:profile:password",
    ]);
    expect(subjects({ who: "new", with: "google", after: "revert", ends: "signed_in" })).toEqual([
      "revert:new:google",
    ]);
    expect(subjects({ who: "password", after: "revert", ends: "signed_in" })).toEqual([
      "revert:profile:password",
    ]);
  });
});

describe("judgePromise", () => {
  describe("that someone gets in", () => {
    const promise: CheckPromise = { name: "p", who: "password", ends: "signed_in" };

    it("is kept when they do", () => {
      const verdict = judge(promise, [check("profile:password", gotIn())]);
      expect(verdict).toEqual({ status: "passed", note: "held for profile:password" });
    });

    it("is broken by a lockout, whatever the check was turned into", () => {
      // Locked out before the change as well: the check passes with a warning.
      const softened = check("profile:password", turnedAway(), { status: "passed" });
      // Accepted by name.
      const accepted = check("profile:password", turnedAway(), { status: "accepted" });
      for (const subject of [softened, accepted]) {
        const verdict = judge(promise, [subject]);
        expect(verdict.status).toBe("failed");
        expect(verdict.reason).toContain("profile:password: stuck at step");
      }
    });

    it("is broken when they got in and the check found something wrong", () => {
      const wrong = gotIn({
        problems: ["signed in as user_2, not as the account made at sign-up"],
      });
      expect(judge(promise, [check("profile:password", wrong)]).status).toBe("failed");
    });

    it("is unverified when nobody could be made to try with", () => {
      const verdict = judge(promise, [
        check("profile:password", undefined, { reason: "could not make someone" }),
      ]);
      expect(verdict.status).toBe("unverified");
      expect(verdict.reason).toContain("could not make someone");
    });

    it("is broken when nobody stands for the people it is about", () => {
      const google: CheckPromise = { name: "p", who: "new", with: "google", ends: "signed_in" };
      const verdict = judge(google, [check("signup:password", gotIn())]);
      expect(verdict.status).toBe("failed");
      expect(verdict.reason).toContain("nobody signed up with google");
    });
  });

  describe("that someone is refused", () => {
    const promise: CheckPromise = { name: "p", who: "new", does: "sign_up", ends: "refused" };

    it("is kept when every way in turns them away", () => {
      const verdict = judge(promise, [
        check("signup:password", turnedAway("refused")),
        check("signup:google", turnedAway("stuck")),
      ]);
      expect(verdict.status).toBe("passed");
    });

    it("is broken by one way in that lets them through", () => {
      const verdict = judge(promise, [
        check("signup:password", turnedAway()),
        check("signup:google", gotIn({ methods: ["sso"] })),
      ]);
      expect(verdict.status).toBe("failed");
      expect(verdict.reason).toBe("signup:google: got in (signed in with sso)");
    });

    it("says a problem several checks share once, naming them all", () => {
      const verdict = judge(promise, [
        check("signup:password", gotIn()),
        check("signup:google", gotIn()),
      ]);
      expect(verdict.reason).toBe(
        "signup:password, signup:google: got in (signed in with password)",
      );
    });

    it("is unverified when the walk broke, which says nothing about the person", () => {
      expect(judge(promise, [check("signup:password", turnedAway("broken"))]).status).toBe(
        "unverified",
      );
    });

    it("is unverified when what stopped them was not about who they are", () => {
      const taken = { ...turnedAway(), problems: ["that name is taken"], inconclusive: true };
      const verdict = judge(promise, [check("signup:password", taken as Outcome)]);
      expect(verdict.status).toBe("unverified");
      expect(verdict.reason).toContain("does not say they may not (that name is taken)");
    });

    it.each(["refused", "stuck", "broken"] as const)(
      "is broken when Zitadel signed somebody in and only the app did not: %s",
      (stopped) => {
        const lost: Outcome = { ...turnedAway(stopped), inconclusive: true, session: ["password"] };
        const verdict = judge(promise, [check("signup:password", lost)]);
        expect(verdict.status).toBe("failed");
        expect(verdict.reason).toContain("Zitadel signed them in, and only the app kept them out");
      },
    );

    it("is broken when they have an account now, whatever stopped them after it", () => {
      for (const stopped of ["refused", "broken"] as const) {
        const created: Outcome = { ...turnedAway(stopped), created: true };
        const verdict = judge(promise, [check("signup:password", created)]);
        expect(verdict.status).toBe("failed");
        expect(verdict.reason).toContain("they have an account now");
      }
    });

    it("says by which door somebody got in past a sign-up that turned them away", () => {
      const beside = gotIn({ by: "by the link to sign up on the sign-in" });
      expect(judge(promise, [check("signup:password", beside)]).reason).toBe(
        "signup:password: got in by the link to sign up on the sign-in (signed in with password)",
      );
    });

    it("is unverified when nobody tried, as with a way in that does not exist", () => {
      const google: CheckPromise = { ...promise, with: "gogle" };
      expect(judge(google, [check("signup:password", turnedAway())]).status).toBe("unverified");
    });
  });

  describe("about what a sign-in brings", () => {
    it("holds a returning user to creating the passkey it names", () => {
      const promise: CheckPromise = { name: "p", who: "password", enrolls: "passkey" };
      const enrolled = gotIn({ enrolled: ["passkey"], methods: ["password", "passkey"] });
      expect(judge(promise, [check("profile:password", enrolled)]).status).toBe("passed");
      const verdict = judge(promise, [check("profile:password", gotIn())]);
      expect(verdict.status).toBe("failed");
      expect(verdict.reason).toContain("without creating a passkey");
      // Naming what they create implies they get in.
      expect(judge(promise, [check("profile:password", turnedAway())]).status).toBe("failed");
    });

    it("holds a provider to filling a property without the person typing it", () => {
      const promise: CheckPromise = {
        name: "p",
        who: "new",
        with: "google",
        from_provider: ["first_name"],
      };
      const filled = gotIn({ methods: ["sso"], fromProvider: ["email", "first_name"] });
      expect(judge(promise, [check("signup:google", filled)]).status).toBe("passed");
      const typed = gotIn({ methods: ["sso"], asked: { first_name: "register-sso" } });
      expect(judge(promise, [check("signup:google", typed)]).reason).toContain(
        'the person had to type it on step "register-sso"',
      );
      const empty = gotIn({ methods: ["sso"] });
      expect(judge(promise, [check("signup:google", empty)]).reason).toContain(
        "no claim landed in it",
      );
    });
  });

  describe("that sessions hold two factor types", () => {
    const promise: CheckPromise = { name: "p", who: "everyone", factors: 2 };
    const strong = gotIn({ methods: ["password", "passkey"], factorTypes: 2 });
    const floor = check("mfa", undefined, { status: "passed" });

    it("is kept when every session does and the skip link is refused", () => {
      const verdict = judge(promise, [check("signup:password", strong), floor]);
      expect(verdict).toEqual({ status: "passed", note: "held for signup:password, mfa" });
    });

    it("is broken by one session on fewer", () => {
      const verdict = judge(promise, [
        check("signup:password", strong),
        check("profile:password", gotIn()),
        floor,
      ]);
      expect(verdict.status).toBe("failed");
      expect(verdict.reason).toBe(
        "profile:password: got in on one factor type (password), not two factor types",
      );
    });

    it("is broken where nothing enforces it, even if every session happens to hold two", () => {
      const verdict = judge(promise, [check("signup:password", strong)]);
      expect(verdict.status).toBe("failed");
      expect(verdict.reason).toContain("MFA is not on");
    });

    it("follows the floor check when that failed or could not be verified", () => {
      const failed = check("mfa", undefined, {
        status: "failed",
        reason: "signed in with only password",
      });
      expect(judge(promise, [check("signup:password", strong), failed]).status).toBe("failed");
      const unverified = check("mfa", undefined, { status: "unverified", reason: "stopped early" });
      expect(judge(promise, [check("signup:password", strong), unverified]).status).toBe(
        "unverified",
      );
    });

    it("says nothing about people who did not get in", () => {
      const verdict = judge(promise, [
        check("signup:password", strong),
        check("profile:password", turnedAway()),
        floor,
      ]);
      expect(verdict.status).toBe("passed");
    });

    it("is unverified when nobody got in at all", () => {
      const narrow: CheckPromise = { name: "p", who: "password", factors: 2 };
      expect(judge(narrow, [check("profile:password", turnedAway())]).status).toBe("unverified");
    });
  });

  it("needs --revert for a promise about the way back", () => {
    const promise: CheckPromise = {
      name: "p",
      who: "everyone",
      after: "revert",
      ends: "signed_in",
    };
    const results = [check("revert:new:password", gotIn())];
    expect(judge(promise, results, false).reason).toContain("--revert");
    expect(judge(promise, results, true).status).toBe("passed");
  });
});

describe("describePromise", () => {
  it.each<[Omit<CheckPromise, "name">, string]>([
    [{ who: "new", does: "sign_up", ends: "refused" }, "a new person who signs up is refused"],
    [
      { who: "new", with: "google", from_provider: ["first_name"] },
      "a new person who signs up with google gets in, with first_name filled in by the provider",
    ],
    [
      { who: "password", ends: "signed_in", enrolls: "passkey" },
      "someone who holds only a password gets in, creating a passkey on the way",
    ],
    [{ who: "everyone", factors: 2 }, "everyone, once in, holds two factor types"],
    [{ who: "everyone", ends: "signed_in", factors: 2 }, "everyone gets in, on two factor types"],
    [{ who: "google", ends: "signed_in" }, "someone with an account through google gets in"],
    [
      { who: "new", with: "entra", after: "revert", ends: "signed_in" },
      "a new person who signs up with entra gets in after a revert",
    ],
  ])("%j", (promise, sentence) => {
    expect(describePromise({ name: "p", ...promise })).toBe(sentence);
  });
});

describe("expectedRefusals", () => {
  const results = [check("signup:password", turnedAway()), check("profile:password", gotIn())];

  it("names the checks a refusal promise turns around", () => {
    const expected = expectedRefusals(
      [
        { name: "closed", who: "new", ends: "refused" },
        { name: "holders", who: "password", ends: "signed_in" },
      ],
      results,
    );
    expect([...expected].map(([id, { name }]) => [id, name])).toEqual([
      ["signup:password", "closed"],
    ]);
  });
});

describe("a refusal of one way to sign up", () => {
  const promise = { name: "no-passwords", who: "new", with: "password", ends: "refused" } as const;
  const judged = (results: PromiseSubject[], more: Partial<CheckPromise> = {}) =>
    judgePromise({ promise: { ...promise, ...more }, results, revert: false }).status;
  const byPasskey = gotIn({ methods: ["passkey"], enrolled: ["passkey"] });

  it("is kept where the login lets people in with the other one", () => {
    expect(judged([check("signup:password", byPasskey)])).toBe("passed");
    expect(judged([check("signup:password", gotIn())])).toBe("failed");
  });

  it("is read from the session Zitadel gave out where the app did not let them in", () => {
    const lost = (...session: string[]) => ({ ...turnedAway("stuck"), session });
    expect(judged([check("signup:password", lost("passkey"))])).toBe("passed");
    expect(judged([check("signup:password", lost("password"))])).toBe("failed");
  });

  it("is broken where nobody can say what the session was proven with", () => {
    expect(judged([check("signup:password", gotIn({ methods: [] }))])).toBe("failed");
  });

  it("is broken by any way in where the promise names none", () => {
    expect(judged([check("signup:password", byPasskey)], { with: undefined })).toBe("failed");
  });

  it("is broken by a way in for people who have an account already", () => {
    expect(judged([check("signin:password", byPasskey)], { does: "sign_in" })).toBe("failed");
  });
});

describe("signUpTries", () => {
  const facts = (
    signsUpWith: "password" | "passkey",
    maySignUpWith: ("password" | "passkey")[] = ["password", "passkey"],
  ) => ({ signsUpWith, maySignUpWith });
  const closed = { name: "closed", who: "new", ends: "refused" } satisfies CheckPromise;
  const named = (way: string): CheckPromise[] => [
    { name: "p", who: "new", with: way, ends: "signed_in" },
  ];

  it("tries what the configuration and the one before it have people choose", () => {
    expect(signUpTries(facts("passkey"), undefined, []).ways).toEqual(["passkey"]);
    expect(signUpTries(facts("passkey"), facts("password"), []).ways).toEqual([
      "password",
      "passkey",
    ]);
  });

  it("tries what a promise names, and leaves connections to their own checks", () => {
    const tries = (way: string) => signUpTries(facts("password"), undefined, named(way));

    expect(tries("passkey")).toEqual({
      ways: ["password", "passkey"],
      extra: new Set(),
      probes: [],
    });
    expect(tries("connection:passkey").ways).toEqual(["password"]);
  });

  it("tries every way there might be where a promise says that nobody new signs up", () => {
    expect(signUpTries(facts("password"), undefined, [closed])).toEqual({
      ways: ["password", "passkey"],
      extra: new Set(["passkey"]),
      probes: [{ ...closed, with: "passkey" }],
    });
    expect(signUpTries(facts("password", ["password"]), undefined, [closed]).ways).toEqual([
      "password",
    ]);
  });

  it.each([
    { ends: "signed_in" as const },
    { ends: undefined, enrolls: "password" as const },
    { ends: undefined, factors: 2 as const },
    { ends: undefined, factors: 2 as const, who: "everyone" },
    { does: "sign_in" as const },
    { after: "revert" as const },
  ])("tries them for any other promise about everybody new, and closes nothing: %o", (more) => {
    expect(signUpTries(facts("password"), undefined, [{ ...closed, ...more }])).toEqual({
      ways: ["password", "passkey"],
      extra: new Set(["passkey"]),
      probes: [],
    });
  });

  it.each([{ who: "password" }, { with: "google" }])(
    "tries nothing more for a promise about somebody else: %o",
    (more) => {
      expect(signUpTries(facts("password"), undefined, [{ ...closed, ...more }]).ways).toEqual([
        "password",
      ]);
    },
  );
});

describe("signedUpWith", () => {
  it("tells who signed up with a credential from who was given another", () => {
    const alone = gotIn({ methods: ["passkey"], enrolled: ["passkey"] });
    const both = gotIn({ methods: ["password", "passkey"], enrolled: ["password", "passkey"] });

    expect(signedUpWith("passkey", alone)).toBe(true);
    expect(signedUpWith("passkey", both)).toBe(false);
    expect(signedUpWith("password", both)).toBe(true);
    expect(signedUpWith("passkey", gotIn())).toBe(false);
    expect(signedUpWith("password", turnedAway())).toBe(false);
    expect(signedUpWith("password", { ...turnedAway(), session: ["password"] })).toBe(true);
  });
});

describe("addedHolders", () => {
  const facts = (userType: string, password: boolean, others: ConfigFacts[] = []) =>
    ({
      userType,
      methods: { password, passkey: true, passkeyAlone: true },
      others,
      schemas: new Set([userType, ...others.map((other) => other.userType)]),
    }) as unknown as ConfigFacts;
  const customers = facts("customer", true);
  const change = facts("customer", true, [facts("partner", false)]);
  const added = (promises: CheckPromise[], before: ConfigFacts | undefined = customers) =>
    addedHolders(change, before, promises).map(({ of, profile }) => `${of}:${profile.key}`);

  it("has whom a promise names under a schema the change adds, whatever that allows", () => {
    expect(added([{ name: "p", who: "password", ends: "signed_in" }])).toEqual([
      "partner:password",
    ]);
  });

  it("has whom that schema gives rise to for a promise about everyone", () => {
    expect(added([{ name: "p", who: "everyone", factors: 2 }])).toEqual(["partner:passkey"]);
  });

  it("has nobody where no promise is about them, or no schema is new", () => {
    expect(added([])).toEqual([]);
    expect(added([{ name: "p", who: "new", ends: "signed_in" }])).toEqual([]);
    expect(added([{ name: "p", who: "everyone", factors: 2 }], change)).toEqual([]);
    expect(
      addedHolders(change, undefined, [{ name: "p", who: "password", ends: "signed_in" }]),
    ).toEqual([]);
  });
});

describe("refusedTitle", () => {
  it.each([
    ["signup:password", "A new person cannot sign up with a password, as promised (closed)"],
    ["signup:google", "A new person cannot sign up with google, as promised (closed)"],
    ["profile:password", "Someone who holds only a password is refused, as promised (closed)"],
    [
      "existing:google",
      "Someone who signed up with google before the change is refused, as promised (closed)",
    ],
    [
      "signup:connection:password",
      "A new person cannot sign up with the password connection, as promised (closed)",
    ],
    [
      "profile:partner:password",
      'Someone of "partner" who holds only a password is refused, as promised (closed)',
    ],
    [
      "revert:profile:passkey",
      "Someone who holds only a passkey is refused after a revert, as promised (closed)",
    ],
  ])("%s", (id, title) => {
    expect(refusedTitle(id, "closed")).toBe(title);
  });

  it("has none for a check that is not about a person", () => {
    expect(refusedTitle("mfa", "closed")).toBeUndefined();
  });
});

describe("a promise that is not kept says why", () => {
  const places = {
    flows: new Map([["passkey", ".zitadel/flows/default-login.json"]]),
    connections: new Map([["google", ".zitadel/connections/google.json"]]),
  };

  it("says what the check that broke it says, with that check's fix", () => {
    const verdict = judge({ name: "p", who: "password", ends: "signed_in", enrolls: "passkey" }, [
      check("profile:password", turnedAway(), {
        explanation: 'Step "passkey" asks for a passkey.',
        suggestedFix: 'Add an action of kind "passkey_register".',
      }),
    ]);
    expect(verdict).toMatchObject({
      status: "failed",
      explanation: 'Step "passkey" asks for a passkey.',
      suggestedFix: 'Add an action of kind "passkey_register".',
    });
  });

  it("falls back to the walk's own words where its check explains nothing", () => {
    const verdict = judge({ name: "p", who: "password", ends: "signed_in" }, [
      check("profile:password", turnedAway()),
    ]);
    expect(verdict.explanation).toBe(
      'Stuck at step "passkey": error.unmet_authentication_requirements.',
    );
    expect(verdict.suggestedFix).toBeUndefined();
  });

  it("explains someone who got in where the promise says refused", () => {
    const verdict = judge({ name: "p", who: "new", ends: "refused" }, [
      check("signup:password", gotIn()),
    ]);
    expect(verdict.explanation).toBe(
      "The promise says this must end in a refusal, and the person got in (signed in with password).",
    );
  });

  it("names the connection's file for a property the provider did not fill", () => {
    const verdict = judgePromise({
      promise: { name: "p", who: "new", with: "google", from_provider: ["first_name"] },
      results: [check("signup:google", gotIn({ asked: { first_name: "register-sso" } }))],
      revert: false,
      places,
    });
    expect(verdict.suggestedFix).toBe(
      'Map a claim the provider sends to "first_name" under "claim_mapping" in .zitadel/connections/google.json.',
    );
  });

  it("names the walks a promise about several people is broken by", () => {
    const verdict = judge({ name: "p", who: "everyone", factors: 2 }, [
      check("signup:password", gotIn()),
      check("profile:password", gotIn()),
      check("mfa", undefined, { status: "passed" }),
    ]);
    expect(verdict.explanation).toBe(
      "The sign-in ended on one factor type (password), and the promise asks for two factor types. That is what happened in signup:password and profile:password.",
    );
  });

  it("adds that MFA is off, and how to turn it on, where two factors are promised without it", () => {
    const verdict = judge({ name: "p", who: "everyone", factors: 2 }, [
      check("signup:password", gotIn()),
    ]);
    expect(verdict.explanation).toContain("MFA is off in this configuration");
    expect(verdict.suggestedFix).toBe(
      'Set "mfa_enforced" to true in .zitadel/policies/authentication.json.',
    );
  });

  it("explains a promise nobody could be read against", () => {
    const verdict = judge({ name: "p", who: "new", with: "google", ends: "signed_in" }, []);
    expect(verdict.explanation).toBe(
      "Nobody signed up with google in this run; the configuration may not offer it. The promise says these people get in, so it is not kept.",
    );
  });

  it("explains a promise it could not read, and has nothing to explain on a pass", () => {
    const unread = judge({ name: "p", who: "password", after: "revert", ends: "signed_in" }, []);
    expect(unread).toMatchObject({
      status: "unverified",
      explanation: "The promise is about the way back, and this run did not go it.",
      suggestedFix: "Run the checks with the revert option on.",
    });
    const kept = judge({ name: "p", who: "password", ends: "signed_in" }, [
      check("profile:password", gotIn()),
    ]);
    expect(kept.explanation).toBeUndefined();
  });
});
