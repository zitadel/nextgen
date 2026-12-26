import { ZitadelLocalVerifier } from "../../src/resource/resource.ts";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelPkceStep, ZitadelStateStep } from "../../src/authorize/authorize.ts";
import {
  ZitadelAccessToken,
  ZitadelPublicCredential,
  ZitadelSealer,
  ZitadelSecret,
  ZitadelSecretCredential,
} from "../../src/credential/credential.ts";
import { ZitadelV4Dialect, ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelServiceGrant } from "../../src/grant/grant.ts";
import { ZitadelClientId, ZitadelKeyId } from "../../src/identifier/identifiers.ts";
import { ZitadelKeySet, ZitadelPemSigner } from "../../src/jose/jose.ts";
import { ZitadelRoleDecider } from "../../src/permission/permission.ts";
import { systemClock, ZitadelMemoryCache, ZitadelMemoryLocker } from "../../src/port/port.ts";
import {
  ZitadelHttpSignatureChecker,
  ZitadelHttpSignatureSender,
} from "../../src/proof/signature.ts";
import {
  ZitadelCookieSession,
  ZitadelMemoryStore,
  ZitadelStoredSession,
} from "../../src/session/session.ts";
import * as contracts from "../../src/testkit/contracts.ts";
import { fakeUser, ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
const signer = new ZitadelPemSigner(privateKey.export({ type: "pkcs8", format: "pem" }) as string, {
  algorithm: "ES256",
  keyId: ZitadelKeyId.from("k1"),
});
const issuer = await ZitadelFakeIssuer.create();
const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
const token = ZitadelAccessToken.from(await issuer.token());
await signer.ready();
const sender = () => new ZitadelHttpSignatureSender(signer);
const secret = ZitadelSecret.from("s".repeat(32));
const lifetime = { idleSeconds: 3600, maxSeconds: 86_400 };

const cases: Readonly<Record<string, readonly contracts.ZitadelContractCase[]>> = {
  cache: contracts.cacheContract(() => new ZitadelMemoryCache()),
  locker: contracts.lockerContract(() => new ZitadelMemoryLocker()),
  signer: contracts.signerContract(() => signer),
  publicCredential: contracts.credentialContract(
    () => new ZitadelPublicCredential(ZitadelClientId.from("c")),
  ),
  secretCredential: contracts.credentialContract(
    () => new ZitadelSecretCredential(ZitadelClientId.from("c"), secret),
  ),
  proofSender: contracts.proofSenderContract(sender),
  proofChecker: contracts.proofCheckerContract(
    () => new ZitadelHttpSignatureChecker([signer.publicKey()]),
    {},
    () =>
      sender().prove(
        new Request("https://api.example.com/", { method: "POST", body: "{}" }),
        undefined,
        undefined,
      ),
  ),
  stateStep: contracts.authorizeStepContract(() => new ZitadelStateStep(crypto)),
  pkceStep: contracts.authorizeStepContract(() => new ZitadelPkceStep(crypto)),
  grant: contracts.grantContract(() => new ZitadelServiceGrant()),
  tokenSource: contracts.tokenSourceContract(() => auth.tokens.service()),
  loginHook: contracts.loginHookContract(() => ({ afterLogin: async (session) => session })),
  cookieSession: contracts.sessionSourceContract(
    () => new ZitadelCookieSession({ sealer: new ZitadelSealer([secret]), lifetime }),
  ),
  sessionStore: contracts.sessionStoreContract(() => new ZitadelMemoryStore()),
  sessionIndex: contracts.sessionIndexContract(() => new ZitadelMemoryStore()),
  logoutReceiver: contracts.logoutReceiverContract(() =>
    new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      sessionSource: new ZitadelStoredSession({
        store: new ZitadelMemoryStore(),
        sealer: new ZitadelSealer([secret]),
        lifetime,
      }),
    }).logout.backChannel(),
  ),
  tokenVerifier: contracts.tokenVerifierContract(
    () =>
      new ZitadelLocalVerifier({
        keys: async () => new ZitadelKeySet(`${issuer.issuer}/keys`, auth.services),
        dialect: auth.dialect,
        clock: issuer.clock,
      }),
    token,
    {
      issuer: issuer.issuer as never,
      audiences: [issuer.clientId as never],
    },
  ),
  decider: contracts.deciderContract(
    () => new ZitadelRoleDecider(),
    [
      {
        principal: auth.dialect.principal({ sub: "a" }),
        subject: { kind: "role", value: "r" } as never,
      },
    ],
  ),
  guard: contracts.guardContract(() => auth.guards.login()),
  dialectV4: contracts.dialectContract(() => new ZitadelV4Dialect()),
  dialectV5: contracts.dialectContract(() => new ZitadelV5Dialect()),
  clock: contracts.clockContract(() => systemClock),
};

describe.each(Object.entries(cases))("the %s contract", (_name, list) => {
  it.each(list)("$name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("a contract", () => {
  it("fails for an implementation that breaks a rule", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addIfAbsent = () => Promise.resolve(true);
    const [, , parallel] = contracts.cacheContract(() => cache);
    await expect(parallel?.run()).rejects.toThrow("not exactly one add won");
    const [guard] = contracts.guardContract(() => ({
      decide: async () => ({ kind: "proceed", principal: fakeUser() as never }),
    }));
    await expect(guard?.run()).rejects.toThrow("passes without a caller");
  });
});
