import { describe, expect, it } from "vitest";

import {
  buildJwt,
  type HandoffErrorKind,
  KEY_ID,
  signHandoffToken,
  verifyHandoffToken,
} from "./crypto.js";

const ISS = "http://localhost:4000";
const header = { alg: "RS256", typ: "JWT", kid: KEY_ID };
const now = () => Math.floor(Date.now() / 1000);
const claims = () => ({ sub: "user-1", iss: ISS, aud: "exchange", nbf: now(), exp: now() + 60 });

describe("verifyHandoffToken", () => {
  it("accepts a token it signed", async () => {
    const token = await signHandoffToken({ sub: "user-1", iss: ISS });

    await expect(verifyHandoffToken(token, { expectedIss: ISS })).resolves.toMatchObject({
      sub: "user-1",
      iss: ISS,
    });
  });

  it.each<[HandoffErrorKind, () => Promise<string>]>([
    ["structure", async () => "not.a-jwt"],
    ["algorithm", async () => buildJwt({ ...header, alg: "none" }, claims())],
    ["algorithm", async () => buildJwt({ ...header, alg: "HS256" }, claims())],
    [
      "signature",
      async () => {
        const token = await buildJwt(header, claims());
        return `${token.slice(0, -2)}${token.endsWith("AA") ? "BB" : "AA"}`;
      },
    ],
    ["audience", async () => buildJwt(header, { ...claims(), aud: "other" })],
    ["expired", async () => buildJwt(header, { ...claims(), exp: now() - 10 })],
    ["not_yet_valid", async () => buildJwt(header, { ...claims(), nbf: now() + 600 })],
  ])("refuses a token with a bad %s", async (kind, forge) => {
    await expect(verifyHandoffToken(await forge(), { expectedIss: ISS })).rejects.toMatchObject({
      kind,
    });
  });

  it("refuses a token from another issuer", async () => {
    const token = await signHandoffToken({ sub: "user-1", iss: "http://evil.example" });

    await expect(verifyHandoffToken(token, { expectedIss: ISS })).rejects.toMatchObject({
      kind: "issuer",
    });
  });
});
