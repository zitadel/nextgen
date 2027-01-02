import {
  createHash,
  createPrivateKey,
  generateKeyPairSync,
  type KeyObject,
  randomBytes,
  sign,
} from "node:crypto";
import { ZitadelAccessToken, ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelSecret } from "../../src/credential/token.ts";
import { ZitadelAuthError, ZitadelChallenge } from "../../src/failure/failure.ts";
import { ZitadelPemSigner } from "../../src/jose/jose.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import {
  bindingChallenges,
  publicRequest,
  readToken,
  ZitadelDPoPChecker,
  ZitadelDPoPSender,
} from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import { proofCheckerContract, proofSenderContract } from "../../src/testkit/contracts.ts";

interface Vector {
  readonly name: string;
  readonly now: number;
  readonly method: string;
  readonly url: string;
  readonly token: string;
  readonly jkt: string;
  readonly proof: string;
  readonly result: string;
}

const vectorPair = generateKeyPairSync("ed25519");
const otherPair = generateKeyPairSync("ed25519");
const esPair = generateKeyPairSync("ec", { namedCurve: "P-256" });

function publicMembers(key: KeyObject): Record<string, string> {
  return key.export({ format: "jwk" }) as Record<string, string>;
}

function thumbprint(key: KeyObject): string {
  const { crv, kty, x, y } = publicMembers(key);
  return createHash("sha256").update(JSON.stringify({ crv, kty, x, y })).digest("base64url");
}

const vectorJkt = thumbprint(vectorPair.publicKey);
const esJkt = thumbprint(esPair.publicKey);

function dpopProof(
  how: {
    claims?: Record<string, unknown>;
    header?: Record<string, unknown>;
    key?: KeyObject;
    signature?: string;
    prefix?: string;
  } = {},
): string {
  const header = {
    alg: "EdDSA",
    jwk: publicMembers(vectorPair.publicKey),
    typ: "dpop+jwt",
    ...how.header,
  };
  const claims = {
    ath: "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
    htm: "GET",
    htu: "https://api.example.com/orders",
    iat: 1700000000,
    jti: "id-1",
    ...how.claims,
  };
  const input = [header, claims]
    .map((part) => Buffer.from(`${how.prefix ?? ""}${JSON.stringify(part)}`).toString("base64url"))
    .join(".");
  const key = how.key ?? vectorPair.privateKey;
  const signature =
    how.signature ??
    sign(header.alg === "ES256" ? "sha256" : null, Buffer.from(input), {
      key,
      dsaEncoding: "ieee-p1363",
    }).toString("base64url");
  return `${input}.${signature}`;
}

const file = {
  ath: "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
  cases: [
    {
      name: "a valid proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof(),
      result: "ok",
    },
    {
      name: "an ES256 proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: esJkt,
      proof: dpopProof({
        header: { alg: "ES256", jwk: publicMembers(esPair.publicKey) },
        key: esPair.privateKey,
      }),
      result: "ok",
    },
    {
      name: "iat at the start of the window",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: 1699999700 } }),
      result: "ok",
    },
    {
      name: "iat at the end of the window",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: 1700000300 } }),
      result: "ok",
    },
    {
      name: "iat too old",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: 1699999699 } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "iat too far ahead",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: 1700000301 } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "no iat",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: undefined } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "iat is text",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { iat: "1700000000" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "no jti",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { jti: undefined } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "another method",
      now: 1700000000,
      method: "DELETE",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof(),
      result: "invalid_dpop_proof",
    },
    {
      name: "htm in lower case",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htm: "get" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "another path",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/other",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof(),
      result: "invalid_dpop_proof",
    },
    {
      name: "another host",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "https://evil.example.com/orders" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "another scheme",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "http://api.example.com/orders" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "htu with user info",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "https://a@api.example.com/orders" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "htu with query, fragment, default port and capitals",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "HTTPS://API.example.com:443/orders?x=1#y" } }),
      result: "ok",
    },
    {
      name: "the query of the request is ignored",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders?page=2",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof(),
      result: "ok",
    },
    {
      name: "an escaped slash is not a slash",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/a/b",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "https://api.example.com/a%2Fb" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "an unreserved character can be escaped",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { htu: "https://api.example.com/%6Frders" } }),
      result: "ok",
    },
    {
      name: "no ath",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { ath: undefined } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "the ath of another token",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { ath: "2SmKENGwc1g33EvYXaxkGw887yekfl1TpU8vP1svz_o" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "another token with this proof",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "stolen",
      jkt: vectorJkt,
      proof: dpopProof(),
      result: "invalid_dpop_proof",
    },
    {
      name: "a key that the token is not bound to",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({
        header: { jwk: publicMembers(otherPair.publicKey) },
        key: otherPair.privateKey,
      }),
      result: "invalid_token",
    },
    {
      name: "a token that is bound to no key",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: "",
      proof: dpopProof(),
      result: "invalid_token",
    },
    {
      name: "signed by another key than the jwk",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ key: otherPair.privateKey }),
      result: "invalid_dpop_proof",
    },
    {
      name: "typ JWT",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { typ: "JWT" } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "no typ",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { typ: undefined } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "no jwk",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { jwk: undefined } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "a jwk with the private key",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { jwk: publicMembers(vectorPair.privateKey) } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "a critical header",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { crit: ["exp"] } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "alg none",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ header: { alg: "none" }, signature: "" }),
      result: "invalid_dpop_proof",
    },
    {
      name: "alg HS256",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({
        header: { alg: "HS256", jwk: { kty: "oct", k: randomBytes(6).toString("base64url") } },
        signature: Buffer.from("sig").toString("base64url"),
      }),
      result: "invalid_dpop_proof",
    },
    {
      name: "not a JWT",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: "abc",
      result: "invalid_dpop_proof",
    },
    {
      name: "too long",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ claims: { jti: "a".repeat(5000) } }),
      result: "invalid_dpop_proof",
    },
    {
      name: "RFC 9449 §7.1, call with a token",
      by: "RFC 9449 §7.1, call with a token",
      now: 1562262618,
      method: "GET",
      url: "https://resource.example.org/protectedresource",
      token: "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
      jkt: "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
      proof:
        "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA",
      result: "ok",
    },
    {
      name: "oauth4webapi 3.8.9 ES256",
      by: "oauth4webapi 3.8.9 ES256",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
      proof:
        "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A",
      result: "ok",
    },
    {
      name: "@modelcontextprotocol/client 2.6.0 ES256",
      by: "@modelcontextprotocol/client 2.6.0 ES256",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
      proof:
        "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q",
      result: "ok",
    },
    {
      name: "@modelcontextprotocol/client 2.6.0 EdDSA",
      by: "@modelcontextprotocol/client 2.6.0 EdDSA",
      now: 1797918984,
      method: "POST",
      url: "https://api.example.com/mcp",
      token: "at-1.example.token",
      jkt: "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
      proof:
        "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ",
      result: "ok",
    },
    {
      name: "byte order mark before the claims",
      now: 1700000000,
      method: "GET",
      url: "https://api.example.com/orders",
      token: "at-1.example.token",
      jkt: vectorJkt,
      proof: dpopProof({ prefix: "\uFEFF" }),
      result: "invalid_dpop_proof",
    },
  ],
  description:
    "DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a fresh replay guard gives result for each case: ok, or the error name of the challenge. jkt is cnf.jkt of the token, empty for a token without cnf. privateKey signs the valid cases; a sender with it and the clock at now writes a header with typ and jwk, and the claims htm, htu, iat, jti, ath.",
  privateKey: publicMembers(vectorPair.privateKey),
  publicKey: publicMembers(vectorPair.publicKey),
  targets: [
    {
      address: "https://api.example.com",
      htu: "https://api.example.com/",
    },
    {
      address: "HTTPS://API.Example.com:443/a?b=1#c",
      htu: "https://api.example.com/a",
    },
    {
      address: "http://localhost:80/a",
      htu: "http://localhost/a",
    },
    {
      address: "http://localhost:8080/a/",
      htu: "http://localhost:8080/a/",
    },
    {
      address: "https://api.example.com/a%2Fb/%7e%20x",
      htu: "https://api.example.com/a%2Fb/~%20x",
    },
  ],
  thumbprint: vectorJkt,
  token: "at-1.example.token",
  window: 300,
} as {
  readonly privateKey: Record<string, string>;
  readonly thumbprint: string;
  readonly token: string;
  readonly ath: string;
  readonly cases: readonly Vector[];
  readonly targets: readonly { readonly address: string; readonly htu: string }[];
};

const vectorPem = createPrivateKey({ key: file.privateKey, format: "jwk" }).export({
  type: "pkcs8",
  format: "pem",
}) as string;

const vectorSigner = new ZitadelPemSigner(vectorPem, { algorithm: "EdDSA" });

const at = (seconds: number) => ({ now: () => new Date(seconds * 1000) });
const system = { now: () => new Date() };

function checker(
  clock: { now(): Date } = system,
  options: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> = {},
) {
  return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache({ clock })), {
    clock,
    ...options,
  });
}

const boundTo = (jkt: string) => (jkt === "" ? {} : { cnf: { jkt } });
const claims = boundTo(file.thumbprint);

function incoming(method: string, url: string, token: string, proof: string): Request {
  return new Request(url, { method, headers: { authorization: `DPoP ${token}`, dpop: proof } });
}

// A fresh request with a valid proof of the key of the vectors.
function proven(clock: { now(): Date } = system, nonce?: string): Promise<Request> {
  return new ZitadelDPoPSender(vectorSigner, { clock }).prove(
    new Request("https://api.example.com/orders"),
    ZitadelAccessToken.from("at"),
    nonce,
  );
}

async function refusal(check: Promise<unknown>): Promise<ZitadelAuthError & { headers?: Headers }> {
  const error = await check.then(
    () => undefined,
    (thrown: unknown) => thrown,
  );
  expect(ZitadelAuthError.is(error)).toBe(true);
  return error as ZitadelAuthError & { headers?: Headers };
}

const part = (jwt: string, index: number) =>
  JSON.parse(Buffer.from(jwt.split(".")[index] as string, "base64url").toString()) as Record<
    string,
    unknown
  >;

describe("DPoPVectors", () => {
  it.each(file.cases)("gives $result for $name", async (one) => {
    const check = checker(at(one.now)).check(
      incoming(one.method, one.url, one.token, one.proof),
      boundTo(one.jkt),
    );
    const got = await check.then(
      () => "ok",
      (error: ZitadelAuthError) => error.serverError,
    );
    expect(got).toBe(one.result);
  });
});

describe("DPoPSender", () => {
  const clock = at(1_700_000_000);

  it("names its key and algorithm", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    await expect(sender.thumbprint()).resolves.toBe(file.thumbprint);
    await expect(sender.algorithm()).resolves.toBe("EdDSA");
  });

  it("signs the method, the address, the token and the nonce", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    const request = new Request("https://API.example.com:443/orders?page=1#x", { method: "POST" });
    const token = ZitadelAccessToken.from(file.token);
    const out = await sender.prove(request, token, "n-1");
    expect(request.headers.get("dpop")).toBeNull();
    expect(out.headers.get("authorization")).toBe(`DPoP ${file.token}`);
    const proof = out.headers.get("dpop") as string;
    expect(part(proof, 0)).toMatchObject({ typ: "dpop+jwt", jwk: { kty: "OKP" } });
    expect(part(proof, 0).jwk).not.toHaveProperty("d");
    expect(part(proof, 1)).toMatchObject({
      htm: "POST",
      htu: "https://api.example.com/orders",
      iat: 1_700_000_000,
      ath: file.ath,
      nonce: "n-1",
    });
    // A token request has no token, and each proof has its own ID.
    const again = await sender.prove(request, undefined, undefined);
    const next = part(again.headers.get("dpop") as string, 1);
    expect(again.headers.get("authorization")).toBeNull();
    expect(next).not.toHaveProperty("ath");
    expect(next).not.toHaveProperty("nonce");
    expect(next.jti).not.toBe(part(proof, 1).jti);
  });

  it.each(proofSenderContract(() => new ZitadelDPoPSender(vectorSigner)))("$name", ({ run }) =>
    run(),
  );
});

describe("DPoPTargets", () => {
  it.each(file.targets)("writes $address as $htu", async ({ address, htu }) => {
    const out = await new ZitadelDPoPSender(vectorSigner).prove(
      new Request(address),
      undefined,
      undefined,
    );
    expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
  });

  it.each([
    ["https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"],
    ["https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"],
    ["https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9"],
  ])("escapes the path of %s as the other libraries do", async (address, htu) => {
    const out = await new ZitadelDPoPSender(vectorSigner).prove(
      new Request(address),
      undefined,
      undefined,
    );
    expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
  });
});

describe("DPoPCheckerContract", () => {
  it.each(
    proofCheckerContract(
      () => checker(),
      claims,
      () => proven(),
    ),
  )("$name", ({ run }) => run());
});

describe("AProofWorksOnce", () => {
  it("keeps a proof used for as long as it is fresh, and no longer refused ones", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    // The client is ahead by the whole window, so the proof stays fresh for two.
    const request = await proven(at(1_700_000_300));
    const one = checker(clock);
    await refusal(one.check(new Request(request, { method: "PUT" }), claims));
    await expect(one.check(request, claims)).resolves.toBeInstanceOf(Headers);
    for (const later of [0, 600]) {
      seconds = 1_700_000_000 + later;
      const error = await refusal(one.check(request, claims));
      expect(error.code).toBe("proof_repeated");
      expect(error.serverError).toBe("invalid_dpop_proof");
    }
  });

  it("fails closed with a cache that fails", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addWithinLimit = () => Promise.reject(new Error("down"));
    const down = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache));
    const error = await refusal(down.check(await proven(), claims));
    expect(error.code).toBe("store_unavailable");
  });
});

describe("AUserHoldsALimitedNumberOfProofs", () => {
  const alice = { ...claims, sub: "alice", client_id: "web" };

  it("refuses the next proof of that user and client only", async () => {
    const one = checker(system, { maxProofsPerUser: 1 });
    const used = await proven();
    await one.check(used, alice);
    const error = await refusal(one.check(await proven(), alice));
    expect([error.code, error.httpStatus]).toEqual(["proof_limit_reached", 429]);
    expect((await refusal(one.check(used, alice))).code).toBe("proof_repeated");
    await expect(one.check(await proven(), { ...alice, sub: "bob" })).resolves.toBeInstanceOf(
      Headers,
    );
    await expect(one.check(await proven(), { ...alice, client_id: "cli" })).resolves.toBeInstanceOf(
      Headers,
    );
  });

  it("keeps a separate limit for each issuer", async () => {
    const one = checker(system, { maxProofsPerUser: 1 });
    for (const user of [alice, claims]) {
      const first = { ...user, iss: "https://a.example" };
      await one.check(await proven(), first);
      expect((await refusal(one.check(await proven(), first))).code).toBe("proof_limit_reached");
      await expect(
        one.check(await proven(), { ...user, iss: "https://b.example" }),
      ).resolves.toBeInstanceOf(Headers);
    }
  });

  it("stores only the hash of the owner", async () => {
    let owner = "";
    const cache = new ZitadelMemoryCache();
    cache.addWithinLimit = (_key, _life, quota) => {
      owner = quota.owner;
      return Promise.resolve("added");
    };
    await new ZitadelDPoPChecker(new ZitadelReplayGuard(cache)).check(await proven(), {
      ...claims,
      iss: 'https://a.example/<é>&"',
      sub: '<a>&/é\u2028\b\u0001"\\',
      client_id: "",
    });
    const raw = '["sub","https://a.example/<é>&\\"","<a>&/é\u2028\\b\\u0001\\"\\\\",""]';
    const sum = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(raw));
    expect(owner).toBe(`zitadel:replay:owner:${Buffer.from(sum).toString("base64url")}`);
  });

  it("counts tokens without a subject against their key", async () => {
    const one = checker(system, { maxProofsPerUser: 1 });
    await one.check(await proven(), claims);
    expect((await refusal(one.check(await proven(), claims))).code).toBe("proof_limit_reached");
    await expect(one.check(await proven(), alice)).resolves.toBeInstanceOf(Headers);
  });

  it("does not count a refused proof", async () => {
    const one = checker(system, { maxProofsPerUser: 1 });
    await refusal(one.check(new Request(await proven(), { method: "PUT" }), alice));
    await expect(one.check(await proven(), alice)).resolves.toBeInstanceOf(Headers);
  });

  it("frees room when a proof expires", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    const one = checker(clock, { maxProofsPerUser: 1 });
    await one.check(await proven(clock), alice);
    seconds += 301;
    await expect(one.check(await proven(clock), alice)).resolves.toBeInstanceOf(Headers);
  });

  it("holds 5000 proofs by default", () => {
    expect(checker().maxProofsPerUser).toBe(5000);
    expect(checker(system, { maxProofsPerUser: 7 }).maxProofsPerUser).toBe(7);
  });
});

describe("DPoPNonce", () => {
  it("asks for its own nonce and renews it after half a window", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    const sealer = new ZitadelSealer([ZitadelSecret.from("0123456789abcdef0123456789abcdef")]);
    const one = checker(clock, { nonce: sealer });
    const ask = async (nonce?: string) => one.check(await proven(clock, nonce), claims);
    const first = await refusal(ask());
    expect(first.serverError).toBe("use_dpop_nonce");
    const fresh = first.headers?.get("dpop-nonce") as string;
    await expect(sealer.open("dpop-nonce", fresh)).resolves.toBe("1700000000");
    expect((await ask(fresh)).get("dpop-nonce")).toBeNull();
    expect((await refusal(ask("forged"))).serverError).toBe("use_dpop_nonce");
    seconds += 180;
    expect((await ask(fresh)).get("dpop-nonce")).not.toBeNull();
    seconds += 180;
    const expired = await refusal(ask(fresh));
    expect(expired.serverError).toBe("use_dpop_nonce");
    expect(expired.headers?.get("dpop-nonce")).not.toBeNull();
  });
});

describe("AProofNeedsOneTokenOfTheDPoPScheme", () => {
  it.each([
    ["two proofs", (h: Headers) => h.append("dpop", h.get("dpop") as string)],
    ["bearer", (h: Headers) => h.set("authorization", "Bearer at")],
    ["no token", (h: Headers) => h.delete("authorization")],
    ["two tokens", (h: Headers) => h.append("authorization", "DPoP at")],
  ])("refuses %s", async (_name, change) => {
    const request = await proven();
    change(request.headers);
    await refusal(checker().check(request, claims));
  });

  it("refuses a cnf claim that is no object", async () => {
    await refusal(checker().check(await proven(), { cnf: "x" }));
  });

  it.each([
    ["Bearer a", { scheme: "Bearer", token: "a" }],
    ["dpop a", { scheme: "DPoP", token: "a" }],
    ["DPoP  a", { scheme: "DPoP", token: "a" }],
    ["Basic a", { scheme: "" }],
    ["DPoP", { scheme: "DPoP", invalid: true }],
    ["DPoP a, b", { scheme: "DPoP", invalid: true }],
    ["Basic a, Bearer b", { scheme: "Bearer", invalid: true }],
  ])("reads the token of %s", (authorization, want) => {
    const request = new Request("https://a.example/", { headers: { authorization } });
    expect(readToken(request)).toEqual(want);
  });

  it("gives a checker the public address and leaves the body of the request", async () => {
    const request = new Request("http://10.0.0.1:8080/a%2Fb?c=1", { method: "POST", body: "x" });
    const seen = publicRequest(request, "https://api.example.com/base", true);
    expect(seen.url).toBe("https://api.example.com/a%2Fb?c=1");
    await expect(seen.text()).resolves.toBe("x");
    await expect(request.text()).resolves.toBe("x");
    const used = publicRequest(request, "https://api.example.com", true);
    expect(used.bodyUsed).toBe(true);
  });

  it("offers Bearer only without a DPoP checker", () => {
    const [only, ...rest] = bindingChallenges({ error: "invalid_token" }, "DPoP", []);
    expect(rest).toEqual([]);
    expect(String(only)).toBe(String(new ZitadelChallenge({ error: "invalid_token" })));
  });
});

describe("DPoPConfiguration", () => {
  const replay = new ZitadelReplayGuard(new ZitadelMemoryCache());

  it.each([
    ["a wide window", { windowSeconds: 360 }],
    ["no window", { windowSeconds: 0 }],
    ["none", { algorithms: ["none"] }],
    ["a shared secret", { algorithms: ["HS256"] }],
    ["no algorithm", { algorithms: [] }],
    ["no sealer", { nonce: {} as ZitadelSealer }],
    ["a limit of no proofs", { maxProofsPerUser: 0 }],
    ["a negative limit", { maxProofsPerUser: -1 }],
    ["a part of a proof", { maxProofsPerUser: 1.5 }],
    ["an endless limit", { maxProofsPerUser: Number.POSITIVE_INFINITY }],
    ["a limit that is no number", { maxProofsPerUser: Number.NaN }],
  ])("refuses %s", (_name, options) => {
    expect(() => new ZitadelDPoPChecker(replay, options)).toThrow("config_invalid");
  });

  it("needs a replay guard", () => {
    expect(() => new ZitadelDPoPChecker(undefined as never)).toThrow("replayGuard");
  });

  it("accepts only its algorithms", async () => {
    const one = checker(system, { algorithms: ["ES256"], allowBearer: true });
    expect([one.allowBearer, one.algorithms, one.bindsKey]).toEqual([true, ["ES256"], true]);
    await refusal(one.check(await proven(), claims));
  });

  it.each(["RS256", "ES384"])("refuses a sender key for %s", async (algorithm) => {
    const { privateKey } =
      algorithm === "RS256"
        ? generateKeyPairSync("rsa", { modulusLength: 2048 })
        : generateKeyPairSync("ec", { namedCurve: "P-384" });
    const pem = privateKey.export({ type: "pkcs8", format: "pem" }) as string;
    const read = await ZitadelPemSigner.fromPem(pem, { algorithm });
    expect(() => new ZitadelDPoPSender(read)).toThrow("dpop");
    // A key that is read on the first use is refused then.
    const later = new ZitadelDPoPSender(new ZitadelPemSigner(pem, { algorithm }));
    await expect(later.thumbprint()).rejects.toThrow("dpop");
  });

  it("refuses no signer", () => {
    expect(() => new ZitadelDPoPSender(undefined as never)).toThrow("dpop");
  });
});
