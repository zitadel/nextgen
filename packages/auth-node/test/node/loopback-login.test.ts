import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelFakeIssuer } from "../../src/node/fake-issuer.ts";
import { ZitadelLoopbackLogin } from "../../src/node/loopback-login.ts";

let issuer: ZitadelFakeIssuer;

beforeAll(async () => {
  issuer = await ZitadelFakeIssuer.listen();
});

afterAll(() => issuer.close());

function loopback() {
  // A tool has no redirect address and no secrets.
  const auth = new ZitadelAuth(
    { issuer: issuer.config().issuer, clientId: issuer.config().clientId },
    { clock: issuer.clock },
  );
  return new ZitadelLoopbackLogin(auth.login);
}

async function browser(address: string, state?: string) {
  const url = new URL(address);
  issuer.nonce = url.searchParams.get("nonce") as string;
  const back = new URL(url.searchParams.get("redirect_uri") as string);
  back.search = `code=c&state=${state ?? url.searchParams.get("state")}`;
  return fetch(back);
}

describe("ZitadelLoopbackLogin", () => {
  it("gets the tokens through the callback on the loopback address", async () => {
    const statuses: number[] = [];
    const tokens = await loopback().login({
      open: async (address) => {
        statuses.push((await browser(address, "other")).status);
        statuses.push((await browser(address)).status);
      },
    });
    expect(statuses).toEqual([404, 200]);
    expect(tokens.refreshToken).toBeDefined();
  });

  it("gives try_again when the wait ends", async () => {
    const signal = AbortSignal.timeout(50);
    await expect(loopback().login({ open: () => undefined, signal })).rejects.toMatchObject({
      code: "try_again",
    });
  });

  it("gives login_refused when the browser cannot be opened", async () => {
    const open = () => {
      throw new Error("no browser");
    };
    await expect(loopback().login({ open })).rejects.toMatchObject({ code: "login_refused" });
  });
});
