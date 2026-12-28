import type { ZitadelAuthorizeStep } from "../authorize/authorize.ts";
import { ZitadelAccessToken, type ZitadelCredential } from "../credential/credential.ts";
import type {
  ZitadelDialect,
  ZitadelExpectation,
  ZitadelTokenVerifier,
} from "../dialect/dialect.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelGrant } from "../grant/grant.ts";
import type { ZitadelGuard } from "../guard/guard.ts";
import {
  type ZitadelAlgorithm,
  type ZitadelClaims,
  type ZitadelDecrypter,
  type ZitadelPublicKey,
  type ZitadelSigner,
  ZitadelStandardAlgorithms,
} from "../jose/jose.ts";
import type { ZitadelLoginHook } from "../login/login.ts";
import type { ZitadelLogoutReceiver } from "../logout/logout.ts";
import type { ZitadelDecider, ZitadelQuestion } from "../permission/permission.ts";
import type { ZitadelCache, ZitadelClock, ZitadelLocker } from "../port/port.ts";
import type { ZitadelProofChecker, ZitadelProofSender } from "../proof/signature.ts";
import type { ZitadelUserSessionSource } from "../session/session.ts";
import type {
  ZitadelSessionIndex,
  ZitadelUserSessionRecord,
  ZitadelUserSessionStore,
} from "../session/sources.ts";
import type { ZitadelTokenSource } from "../token/token.ts";
import { fakeUser } from "./fakes.ts";

/**
 * One rule of a contract. `run` rejects when the rule is broken. It works with
 * any test runner.
 *
 * @example
 * ```ts
 * for (const { name, run } of cacheContract(() => new MyCache())) {
 *   it(name, run);
 * }
 * ```
 */
export interface ZitadelContractCase {
  readonly name: string;
  run(): Promise<void>;
}

function check(passed: boolean, what: string): void {
  if (!passed) {
    throw new Error(what);
  }
}

// The code of the failure of the work, or "" for another error.
async function refused(work: () => unknown): Promise<string | undefined> {
  try {
    await work();
    return undefined;
  } catch (error) {
    return ZitadelAuthError.is(error) ? error.code : "";
  }
}

// Keys differ between runs, so that a shared store can be tested again.
const unique = (name: string): string => `contract:${crypto.randomUUID()}:${name}`;

const wait = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));

function one(name: string, run: () => Promise<void>): readonly ZitadelContractCase[] {
  return [{ name, run }];
}

/**
 * The rules of a cache.
 *
 * @example
 * ```ts
 * for (const { name, run } of cacheContract(() => new MyCache())) {
 *   it(name, run);
 * }
 * ```
 */
export function cacheContract(
  create: () => ZitadelCache | Promise<ZitadelCache>,
): readonly ZitadelContractCase[] {
  return [
    {
      name: "does not find a missing key",
      async run() {
        check((await (await create()).get(unique("missing"))) === undefined, "a missing key");
      },
    },
    {
      name: "gives a value until it expires",
      async run() {
        const cache = await create();
        const key = unique("value");
        await cache.put(key, "v", 1);
        check((await cache.get(key)) === "v", "the value is lost");
        await wait(1100);
        check((await cache.get(key)) === undefined, "the value does not expire");
      },
    },
    {
      name: "lets one of 1,000 parallel adds win",
      async run() {
        const cache = await create();
        const key = unique("add");
        const added = await Promise.all(
          Array.from({ length: 1000 }, () => cache.addIfAbsent(key, 60)),
        );
        check(added.filter(Boolean).length === 1, "not exactly one add won");
      },
    },
    {
      name: "adds exactly the limit of 100 parallel keys of one owner",
      async run() {
        const cache = await create();
        const quota = { owner: unique("owner"), limit: 10 };
        const outcomes = await Promise.all(
          Array.from({ length: 100 }, () => cache.addWithinLimit(unique("key"), 60, quota)),
        );
        check(outcomes.filter((one) => one === "added").length === 10, "not exactly the limit");
        check(outcomes.filter((one) => one === "over_limit").length === 90, "not over the limit");
      },
    },
    {
      name: "finds a present key at the limit and keeps other owners free",
      async run() {
        const cache = await create();
        const key = unique("key");
        const quota = { owner: unique("owner"), limit: 1 };
        check((await cache.addWithinLimit(key, 60, quota)) === "added", "not added");
        check((await cache.addWithinLimit(key, 60, quota)) === "present", "a repeat is not found");
        check(
          (await cache.addWithinLimit(unique("key"), 60, quota)) === "over_limit",
          "the limit does not hold",
        );
        check((await cache.addWithinLimit(key, 60, quota)) === "present", "a used key was removed");
        const other = { owner: unique("owner"), limit: 1 };
        check(
          (await cache.addWithinLimit(unique("key"), 60, other)) === "added",
          "another owner is refused",
        );
      },
    },
    {
      name: "does not count an expired key",
      async run() {
        const cache = await create();
        const quota = { owner: unique("owner"), limit: 1 };
        await cache.addWithinLimit(unique("key"), 1, quota);
        await wait(1100);
        check((await cache.addWithinLimit(unique("key"), 1, quota)) === "added", "no room");
      },
    },
  ];
}

/**
 * The rules of a locker: 200 jobs on one key all run, and never two at once.
 *
 * @example
 * ```ts
 * for (const { name, run } of lockerContract(() => new MyLocker())) {
 *   it(name, run);
 * }
 * ```
 */
export function lockerContract(
  create: () => ZitadelLocker | Promise<ZitadelLocker>,
): readonly ZitadelContractCase[] {
  const times = { leaseSeconds: 60, waitSeconds: 60 };
  return [
    {
      name: "runs every job and never two at once",
      async run() {
        const locker = await create();
        const key = unique("lock");
        let running = 0;
        let most = 0;
        let ran = 0;
        await Promise.all(
          Array.from({ length: 200 }, () =>
            locker.withLock(
              key,
              async () => {
                running += 1;
                most = Math.max(most, running);
                await Promise.resolve();
                ran += 1;
                running -= 1;
              },
              times,
            ),
          ),
        );
        check(most === 1, "two jobs ran at once");
        check(ran === 200, "a job did not run");
      },
    },
    {
      name: "keeps the error of the job",
      async run() {
        const wanted = new Error("job failed");
        let found: unknown;
        try {
          await (await create()).withLock(unique("lock"), () => Promise.reject(wanted), times);
        } catch (error) {
          found = error;
        }
        check(found === wanted, "the error of the job is lost");
      },
    },
  ];
}

async function verifies(
  algorithm: ZitadelAlgorithm,
  key: ZitadelPublicKey,
  data: Uint8Array,
  signature: Uint8Array,
): Promise<void> {
  check(algorithm.name !== "" && algorithm.name !== "none", "the name");
  check(await algorithm.verify(key, data, signature), "a valid signature is refused");
  const changed = Uint8Array.from(signature);
  const middle = Math.floor(changed.length / 2);
  changed[middle] = (changed[middle] as number) ^ 1;
  check(!(await algorithm.verify(key, data, changed)), "a changed signature passes");
  check(
    !(await algorithm.verify(key, Uint8Array.of(...data, 120), signature)),
    "changed data passes",
  );
  check(!(await algorithm.verify(key, data, new Uint8Array())), "an empty signature passes");
}

/**
 * The rules of a signature type, with a valid signature of the data.
 *
 * @example
 * ```ts
 * for (const { name, run } of algorithmContract(algorithm, key, data, signature)) {
 *   it(name, run);
 * }
 * ```
 */
export function algorithmContract(
  algorithm: ZitadelAlgorithm,
  key: ZitadelPublicKey,
  data: Uint8Array,
  signature: Uint8Array,
): readonly ZitadelContractCase[] {
  return one("accepts only the signature of the data", () =>
    verifies(algorithm, key, data, signature),
  );
}

/**
 * The rules of a signer: its signatures verify with its public key.
 *
 * @example
 * ```ts
 * for (const { name, run } of signerContract(() => new MySigner())) {
 *   it(name, run);
 * }
 * ```
 */
export function signerContract(
  create: () => ZitadelSigner | Promise<ZitadelSigner>,
): readonly ZitadelContractCase[] {
  return one("signs what its public key verifies", async () => {
    const signer = await create();
    const data = new TextEncoder().encode("header.payload");
    const signature = await signer.sign(data);
    const key = signer.publicKey();
    const algorithm = ZitadelStandardAlgorithms.find((found) => found.name === key.algorithm);
    check(algorithm !== undefined, `unknown algorithm ${key.algorithm}`);
    await verifies(algorithm as ZitadelAlgorithm, key, data, signature);
  });
}

/**
 * The rules of a decrypter, with a token for its key.
 *
 * @example
 * ```ts
 * for (const { name, run } of decrypterContract(() => new MyDecrypter(), jwe, "plain")) {
 *   it(name, run);
 * }
 * ```
 */
export function decrypterContract(
  create: () => ZitadelDecrypter | Promise<ZitadelDecrypter>,
  jwe: string,
  plaintext: string,
): readonly ZitadelContractCase[] {
  return one("opens its token and no changed one", async () => {
    const decrypter = await create();
    check((await decrypter.decrypt(jwe)) === plaintext, "another text");
    const at = jwe.lastIndexOf(".") + 3;
    const changed = `${jwe.slice(0, at)}${jwe[at] === "A" ? "B" : "A"}${jwe.slice(at + 1)}`;
    for (const bad of [changed, "a.b.c.d.e", ""]) {
      check((await refused(() => decrypter.decrypt(bad))) !== undefined, "a changed token opens");
    }
  });
}

/**
 * The rules of a credential: it adds the proof to a copy of the request.
 *
 * @example
 * ```ts
 * for (const { name, run } of credentialContract(() => new MyCredential())) {
 *   it(name, run);
 * }
 * ```
 */
export function credentialContract(
  create: () => ZitadelCredential | Promise<ZitadelCredential>,
): readonly ZitadelContractCase[] {
  return one("adds its proof and never changes its input", async () => {
    const credential = await create();
    const url = "https://id.example.com/oauth/v2/token";
    const body = new URLSearchParams({ grant_type: "client_credentials" });
    const headers = {};
    for (let round = 0; round < 2; round += 1) {
      const out = await credential.authenticate({ url, headers, body });
      check(out.url === url && out.body.get("grant_type") !== null, "the request is lost");
      check(body.size === 1 && Object.keys(headers).length === 0, "the input is changed");
    }
  });
}

/**
 * The rules of a proof sender.
 *
 * @example
 * ```ts
 * for (const { name, run } of proofSenderContract(() => new MySender())) {
 *   it(name, run);
 * }
 * ```
 */
export function proofSenderContract(
  create: () => ZitadelProofSender | Promise<ZitadelProofSender>,
): readonly ZitadelContractCase[] {
  return one("adds a proof and keeps the request", async () => {
    const sender = await create();
    const url = "https://api.example.com/orders?page=1";
    const request = new Request(url, { method: "POST", body: '{"a":1}' });
    const before = JSON.stringify([...request.headers]);
    const out = await sender.prove(request, ZitadelAccessToken.from("access"), "nonce");
    check(out.method === "POST" && out.url === url, "the request is changed");
    check(JSON.stringify([...out.headers]) !== before, "no proof is added");
    check((await out.text()) === '{"a":1}', "the body is lost");
  });
}

/**
 * The rules of a proof checker.
 *
 * @param proven builds a fresh request with a valid proof for the claims.
 * @example
 * ```ts
 * for (const { name, run } of proofCheckerContract(() => new MyChecker(), claims, proven)) {
 *   it(name, run);
 * }
 * ```
 */
export function proofCheckerContract(
  create: () => ZitadelProofChecker | Promise<ZitadelProofChecker>,
  claims: ZitadelClaims,
  proven: () => Request | Promise<Request>,
): readonly ZitadelContractCase[] {
  return one("accepts only a valid proof", async () => {
    const checker = await create();
    await checker.check(await proven(), claims);
    const changed = new Request(await proven(), { method: "DELETE" });
    const bare = new Request("https://api.example.com/");
    for (const request of [changed, bare]) {
      const code = await refused(() => checker.check(request, claims));
      check(code !== undefined && code !== "", "a request passes or fails without a code");
    }
  });
}

/**
 * The rules of a step of the login: it accepts what it prepares, and it keeps
 * the parameters of earlier steps.
 *
 * @example
 * ```ts
 * for (const { name, run } of authorizeStepContract(() => new MyStep())) {
 *   it(name, run);
 * }
 * ```
 */
export function authorizeStepContract(
  create: () => ZitadelAuthorizeStep | Promise<ZitadelAuthorizeStep>,
): readonly ZitadelContractCase[] {
  return one("accepts its own answer and keeps parameters", async () => {
    const step = await create();
    const out = await step.prepare({ params: new URLSearchParams({ client_id: "app" }) });
    check(out.params.get("client_id") === "app", "a parameter is lost");
    await step.accept({
      params: new URLSearchParams({ code: "c", state: out.state ?? "" }),
      state: out.state ?? "",
      nonce: out.nonce ?? "",
      verifier: out.verifier ?? "",
      issuer: "https://id.example.com",
      issuerRequired: false,
    });
  });
}

/**
 * The rules of a grant.
 *
 * @example
 * ```ts
 * for (const { name, run } of grantContract(() => new MyGrant())) {
 *   it(name, run);
 * }
 * ```
 */
export function grantContract(
  create: () => ZitadelGrant | Promise<ZitadelGrant>,
): readonly ZitadelContractCase[] {
  return one("names its grant type and no client", async () => {
    const grant = await create();
    for (let round = 0; round < 2; round += 1) {
      const params = await grant.parameters();
      check(Boolean(params.get("grant_type")), "no grant_type");
      for (const name of ["client_id", "client_secret", "client_assertion"]) {
        check(!params.has(name), `the credential adds ${name}, and the grant does not`);
      }
    }
  });
}

/**
 * The rules of a token source.
 *
 * @example
 * ```ts
 * for (const { name, run } of tokenSourceContract(() => new MySource())) {
 *   it(name, run);
 * }
 * ```
 */
export function tokenSourceContract(
  create: () => ZitadelTokenSource | Promise<ZitadelTokenSource>,
): readonly ZitadelContractCase[] {
  return one("gives a token each time", async () => {
    const source = await create();
    for (let round = 0; round < 2; round += 1) {
      check((await source.token()).reveal() !== "", "no token");
    }
  });
}

/**
 * The rules of a login hook: it keeps the user, or refuses with an error of the
 * library.
 *
 * @example
 * ```ts
 * for (const { name, run } of loginHookContract(() => new MyHook())) {
 *   it(name, run);
 * }
 * ```
 */
export function loginHookContract(
  create: () => ZitadelLoginHook | Promise<ZitadelLoginHook>,
): readonly ZitadelContractCase[] {
  return one("keeps the user or refuses with a code", async () => {
    const hook = await create();
    const session = fakeUser();
    let out: typeof session | undefined;
    const code = await refused(async () => {
      out = await hook.afterLogin(session);
    });
    if (code === undefined) {
      check(out?.userId === session.userId && out?.id === session.id, "another session");
    } else {
      check(code !== "", "a refusal has a code, such as login_refused");
    }
  });
}

function withCookies(cookies: readonly string[]): Request {
  const kept = cookies
    .map((cookie) => cookie.split(";")[0] as string)
    .filter((pair) => !pair.endsWith("="));
  return new Request("https://app.example.com/", { headers: { cookie: kept.join("; ") } });
}

/**
 * The rules of a session source that keeps the session in cookies.
 *
 * @example
 * ```ts
 * for (const { name, run } of sessionSourceContract(() => new MySource())) {
 *   it(name, run);
 * }
 * ```
 */
export function sessionSourceContract(
  create: () => ZitadelUserSessionSource | Promise<ZitadelUserSessionSource>,
): readonly ZitadelContractCase[] {
  return one("saves, loads and ends a session", async () => {
    const source = await create();
    check((await source.load(withCookies([]))) === undefined, "a session without a cookie");
    const user = fakeUser();
    const cookies = await source.save(user);
    check(cookies.length > 0, "no cookie");
    for (const cookie of cookies) {
      check(/; HttpOnly/i.test(cookie) && /; Path=\/(;|$)/i.test(cookie), "cookie attributes");
      check(!/; Domain=/i.test(cookie), "a cookie for a domain");
    }
    const loaded = await source.load(withCookies(cookies));
    check(loaded?.userId === user.userId, "the session is not loaded");
    const ended = await source.end(loaded as never);
    check(
      ended.some((cookie) => /; Max-Age=0/i.test(cookie)),
      "the cookie is not cleared",
    );
  });
}

function record(id: string): ZitadelUserSessionRecord {
  return {
    id: unique(id) as ZitadelUserSessionRecord["id"],
    userId: unique("user") as ZitadelUserSessionRecord["userId"],
    serverSessionId: unique(`sid-${id}`) as ZitadelUserSessionRecord["serverSessionId"],
    data: "sealed",
    expiresAt: new Date(Date.now() + 3_600_000),
  };
}

/**
 * The rules of a session store.
 *
 * @example
 * ```ts
 * for (const { name, run } of sessionStoreContract(() => new MyStore())) {
 *   it(name, run);
 * }
 * ```
 */
export function sessionStoreContract(
  create: () => ZitadelUserSessionStore | Promise<ZitadelUserSessionStore>,
): readonly ZitadelContractCase[] {
  return one("never brings a deleted session back", async () => {
    const store = await create();
    const first = record("one");
    check((await store.read(first.id)) === undefined, "a record that was never created");
    check(!(await store.updateIfPresent(first)), "updated a missing record");
    await store.create(first);
    const found = await store.read(first.id);
    check(found?.userId === first.userId && found?.data === "sealed", "the record is lost");
    check(await store.updateIfPresent({ ...first, data: "renewed" }), "no update");
    check((await store.read(first.id))?.data === "renewed", "the update is lost");
    await store.delete(first.id);
    await store.delete(first.id);
    // A renewal that ends after a logout must not bring the session back.
    check(!(await store.updateIfPresent(first)), "updated a deleted session");
    check((await store.read(first.id)) === undefined, "the session is back");
  });
}

/**
 * A store that back-channel logout can use.
 */
export interface ZitadelIndexedStore extends ZitadelUserSessionStore, ZitadelSessionIndex {}

/**
 * The rules of a session index, which back-channel logout uses.
 *
 * @example
 * ```ts
 * for (const { name, run } of sessionIndexContract(() => new MyStore())) {
 *   it(name, run);
 * }
 * ```
 */
export function sessionIndexContract(
  create: () => ZitadelIndexedStore | Promise<ZitadelIndexedStore>,
): readonly ZitadelContractCase[] {
  return one("deletes by server session and by user", async () => {
    const store = await create();
    const first = record("one");
    const second = { ...record("two"), userId: first.userId };
    const other = record("other");
    for (const each of [first, second, other]) {
      await store.create(each);
    }
    const left = async () =>
      (await Promise.all([first, second, other].map((each) => store.read(each.id))))
        .map((found) => (found === undefined ? "0" : "1"))
        .join("");
    await store.deleteByServerSession(first.serverSessionId as never);
    check((await left()) === "011", "by server session");
    await store.deleteByUser(first.userId);
    check((await left()) === "001", "by user");
    await store.deleteByUser(unique("nobody") as never);
  });
}

/**
 * The rules of a logout receiver: it refuses what is not a logout message.
 *
 * @example
 * ```ts
 * for (const { name, run } of logoutReceiverContract(() => auth.logout.backChannel())) {
 *   it(name, run);
 * }
 * ```
 */
export function logoutReceiverContract(
  create: () => ZitadelLogoutReceiver | Promise<ZitadelLogoutReceiver>,
): readonly ZitadelContractCase[] {
  return one("refuses what is not a logout message", async () => {
    const receiver = await create();
    const url = "https://app.example.com/auth/backchannel-logout";
    const form = (body: string) =>
      new Request(url, { method: "POST", body: new URLSearchParams(body) });
    for (const request of [
      new Request(url),
      form(""),
      form("logout_token=nonsense"),
      form("logout_token=eyJhbGciOiJub25lIn0.e30."),
    ]) {
      check((await receiver.receive(request)).status >= 400, "accepted");
    }
  });
}

/**
 * The rules of a token verifier, with a token that meets the expectation.
 *
 * @example
 * ```ts
 * for (const { name, run } of tokenVerifierContract(() => verifier, token, want)) {
 *   it(name, run);
 * }
 * ```
 */
export function tokenVerifierContract(
  create: () => ZitadelTokenVerifier | Promise<ZitadelTokenVerifier>,
  valid: ZitadelAccessToken,
  want: ZitadelExpectation,
): readonly ZitadelContractCase[] {
  return one("accepts a token for its audience only", async () => {
    const verifier = await create();
    check((await verifier.verify(valid, want)).id !== "", "no principal");
    const other = { ...want, audiences: ["https://another.example.com" as never] as const };
    check(
      (await refused(() => verifier.verify(valid, other as never))) !== undefined,
      "a token for another audience passes",
    );
    const code = await refused(() => verifier.verify(ZitadelAccessToken.from("nonsense"), want));
    check(code !== undefined && code !== "", "nonsense passes or fails without a code");
  });
}

/**
 * The rules of a decider: one answer for each question, in order, and the same
 * answers again.
 *
 * @example
 * ```ts
 * for (const { name, run } of deciderContract(() => new MyDecider(), questions)) {
 *   it(name, run);
 * }
 * ```
 */
export function deciderContract(
  create: () => ZitadelDecider | Promise<ZitadelDecider>,
  questions: readonly ZitadelQuestion[],
): readonly ZitadelContractCase[] {
  return one("answers each question the same way each time", async () => {
    const decider = await create();
    check((await decider.decide([])).length === 0, "an answer without a question");
    const first = await decider.decide(questions);
    check(first.length === questions.length, "not one answer for each question");
    check(JSON.stringify(await decider.decide(questions)) === JSON.stringify(first), "changes");
  });
}

/**
 * The rules of a guard: a request without a session or a token does not pass.
 *
 * @example
 * ```ts
 * for (const { name, run } of guardContract(() => auth.guards.login())) {
 *   it(name, run);
 * }
 * ```
 */
export function guardContract(
  create: () => ZitadelGuard | Promise<ZitadelGuard>,
): readonly ZitadelContractCase[] {
  return one("lets no request pass without a caller", async () => {
    const guard = await create();
    for (const method of ["GET", "POST"]) {
      const result = await guard.decide(new Request("https://app.example.com/private", { method }));
      check(result.kind !== "proceed", `${method} passes without a caller`);
    }
  });
}

/**
 * The rules of a dialect.
 *
 * @example
 * ```ts
 * for (const { name, run } of dialectContract(() => new MyDialect())) {
 *   it(name, run);
 * }
 * ```
 */
export function dialectContract(
  create: () => ZitadelDialect | Promise<ZitadelDialect>,
): readonly ZitadelContractCase[] {
  return one("reads the caller of the claims", async () => {
    const dialect = await create();
    const token = ZitadelAccessToken.from("t");
    check(dialect.principal({ sub: "ada" }, token).id === "ada", "another caller");
    check(
      (await refused(() => dialect.principal({}, token))) !== undefined,
      "claims without sub give a caller",
    );
    check(!dialect.scopes(undefined, undefined, []).includes("" as never), "an empty scope");
  });
}

/**
 * The rules of a clock: it gives the current time, which does not go back.
 *
 * @example
 * ```ts
 * for (const { name, run } of clockContract(() => new MyClock())) {
 *   it(name, run);
 * }
 * ```
 */
export function clockContract(
  create: () => ZitadelClock | Promise<ZitadelClock>,
): readonly ZitadelContractCase[] {
  return one("never goes back", async () => {
    const clock = await create();
    const first = clock.now().getTime();
    await wait(5);
    check(clock.now().getTime() >= first, "the time goes back");
  });
}
