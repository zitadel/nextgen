import {
  ZitadelIssuerStep,
  ZitadelResourceStep,
  ZitadelAssuranceStep,
} from "../../src/authorize/authorize.ts";
import { ZitadelRefreshToken } from "../../src/credential/token.ts";
import {
  ZitadelAssertionGrant,
  ZitadelCodeGrant,
  ZitadelRefreshGrant,
} from "../../src/grant/grant.ts";
import { ZitadelPemDecrypter } from "../../src/jose/jose.ts";
import { ZitadelLocalVerifier } from "../../src/resource/verifier.ts";
import { createCipheriv, generateKeyPairSync, publicEncrypt, randomBytes } from "node:crypto";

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
import { ZitadelClientId, ZitadelKeyId } from "../../src/identifier/identifier.ts";
import { ZitadelPemSigner } from "../../src/jose/jose.ts";
import { ZitadelKeySet } from "../../src/jose/keyset.ts";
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
} from "../../src/session/sources.ts";
import * as contracts from "../../src/testkit/contracts.ts";
import { fakeUser } from "../../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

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

const cases = {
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

type Lists = Readonly<Record<string, readonly contracts.ZitadelContractCase[]>>;

const rows = (lists: Lists) =>
  Object.entries(lists).flatMap(([contract, list]) => list.map((one) => ({ contract, ...one })));

const rsaPair = generateKeyPairSync("rsa", { modulusLength: 2048 });

function helloToken(): string {
  const head = Buffer.from('{"alg":"RSA-OAEP-256","enc":"A256GCM"}').toString("base64url");
  const key = randomBytes(32);
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key, iv);
  cipher.setAAD(Buffer.from(head));
  const sealed = Buffer.concat([cipher.update("hello"), cipher.final()]);
  const wrapped = publicEncrypt({ key: rsaPair.publicKey, oaepHash: "sha256" }, key);
  const parts = [wrapped, iv, sealed, cipher.getAuthTag()];
  return [head, ...parts.map((part) => part.toString("base64url"))].join(".");
}

const jwe = helloToken();
const decrypter = () =>
  new ZitadelPemDecrypter(rsaPair.privateKey.export({ type: "pkcs8", format: "pem" }) as string);

describe("ApplicationContracts", () => {
  it.each(
    rows({
      tokenSource: cases.tokenSource,
      loginHook: cases.loginHook,
      logoutReceiver: cases.logoutReceiver,
      tokenVerifier: cases.tokenVerifier,
      guard: cases.guard,
      dialectV4: cases.dialectV4,
      dialectV5: cases.dialectV5,
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("CredentialAndGrantContracts", () => {
  it.each(
    rows({
      publicCredential: cases.publicCredential,
      secretCredential: cases.secretCredential,
      grant: cases.grant,
      codeGrant: contracts.grantContract(
        () =>
          new ZitadelCodeGrant({
            code: "c",
            redirectUrl: "https://app.example.com/cb",
            verifier: "v",
          }),
      ),
      refreshGrant: contracts.grantContract(
        () => new ZitadelRefreshGrant(ZitadelRefreshToken.from("r")),
      ),
      assertionGrant: contracts.grantContract(
        () =>
          new ZitadelAssertionGrant({ signer, subject: "u", audience: "https://id.example.com" }),
      ),
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("DeciderContract", () => {
  it.each(
    rows({
      decider: cases.decider,
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("KeyContracts", () => {
  it.each(
    rows({
      signer: cases.signer,
      decrypter: contracts.decrypterContract(decrypter, jwe, "hello"),
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("PortContracts", () => {
  it.each(
    rows({
      cache: cases.cache,
      locker: cases.locker,
      clock: cases.clock,
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });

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

describe("ProofAndStepContracts", () => {
  it.each(
    rows({
      proofSender: cases.proofSender,
      proofChecker: cases.proofChecker,
      stateStep: cases.stateStep,
      pkceStep: cases.pkceStep,
      issuerStep: contracts.authorizeStepContract(() => new ZitadelIssuerStep()),
      resourceStep: contracts.authorizeStepContract(
        () => new ZitadelResourceStep(["https://api.example.com" as never]),
      ),
      assuranceStep: contracts.authorizeStepContract(() => new ZitadelAssuranceStep({})),
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});

describe("SessionContracts", () => {
  it.each(
    rows({
      cookieSession: cases.cookieSession,
      sessionStore: cases.sessionStore,
      sessionIndex: cases.sessionIndex,
    }),
  )("$contract: $name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});
