import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { fakeSigner, fakeUser } from "../../src/testkit/fakes.ts";
import { authorizedFetch } from "../../src/token/client.ts";

const source = { token: async () => fakeUser().accessToken() };

describe("ClientSendsTheTokenToOneOriginOnly", () => {
  it("adds the token and refuses redirects", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    await authorizedFetch(source, { fetch })("https://api.example/orders");
    const sent = fetch.mock.calls[0]?.[0] as Request;
    expect(sent.headers.get("authorization")).toBe("Bearer fake-access-token");
    expect(sent.redirect).toBe("error");
  });

  it("never sends the token to another origin", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    const api = authorizedFetch(source, { fetch, origins: ["https://api.example"] });
    await api("https://evil.example/");
    const sent = fetch.mock.calls[0]?.[0] as Request;
    expect(sent.headers.get("authorization")).toBeNull();
  });

  it("applies a proof", async () => {
    const fetch = vi.fn<typeof globalThis.fetch>(async () => new Response());
    const proof = {
      prove: async (request: Request) => {
        request.headers.set("x-proof", "1");
        return request;
      },
    };
    await authorizedFetch(source, { fetch, proof })("https://api.example/");
    const sent = fetch.mock.calls[0]?.[0] as Request;
    expect(sent.headers.get("x-proof")).toBe("1");
  });

  it("adds the proof of the application to an authorized fetch", async () => {
    const source = {
      token: () => Promise.resolve(ZitadelAccessToken.from("t")),
      proof: {
        prove: (request: Request) => {
          request.headers.set("x-proof", "yes");
          return Promise.resolve(request);
        },
      },
    };
    const seen: (string | null)[] = [];
    const api = authorizedFetch(source, {
      fetch: (input) => {
        seen.push((input as Request).headers.get("x-proof"));
        return Promise.resolve(new Response());
      },
    });
    await api("https://api.example.com/");
    expect(seen).toEqual(["yes"]);
  });

  it("refuses plain http and keeps other origins without a token", async () => {
    const seen: (string | null)[] = [];
    const fetch: typeof globalThis.fetch = async (input) => {
      seen.push((input as Request).headers.get("authorization"));
      return new Response();
    };
    const api = authorizedFetch(source, { fetch });
    await api("https://api.example/");
    await api("https://other.example/");
    expect(seen).toEqual(["Bearer fake-access-token", null]);
    await expect(authorizedFetch(source, { fetch })("http://api.example/")).rejects.toMatchObject({
      code: "config_invalid",
      details: { field: "resource" },
    });
    expect(seen).toHaveLength(2);
  });
});

const claimsOf = (request: Request) => {
  const part = (request.headers.get("dpop") as string).split(".")[1] as string;
  return JSON.parse(atob(part.replace(/-/g, "+").replace(/_/g, "/"))) as Record<string, unknown>;
};

// An API that asks for the nonce n-1, and at /always for one more each time.
async function proven() {
  const seen: Request[] = [];
  const fetch: typeof globalThis.fetch = async (input) => {
    const request = input as Request;
    seen.push(request.clone());
    if (claimsOf(request).nonce !== "n-1" || request.url.endsWith("/always")) {
      return new Response(null, {
        status: 401,
        headers: {
          "dpop-nonce": "n-1",
          "www-authenticate": 'Bearer, DPoP error="use_dpop_nonce", algs="ES256"',
        },
      });
    }
    return new Response(await request.text());
  };
  const sender = new ZitadelDPoPSender(await fakeSigner());
  const api = () => authorizedFetch(source, { fetch, proof: sender });
  return { api, seen };
}

const url = "https://api.example/orders";

describe("ClientSendsAProofAndTheNonce", () => {
  it("learns the nonce, sends the body again and keeps the nonce", async () => {
    const { api, seen } = await proven();
    const client = api();
    const first = await client(url, { method: "POST", body: "order" });
    await expect(first.text()).resolves.toBe("order");
    expect(seen).toHaveLength(2);
    expect(seen[1]?.headers.get("authorization")).toBe("DPoP fake-access-token");
    expect(seen[1]?.redirect).toBe("error");
    expect((await client(url)).status).toBe(200);
    expect(seen).toHaveLength(3);
    expect(new Set(seen.map((one) => claimsOf(one).jti)).size).toBe(3);
  });

  it("tries only once more", async () => {
    const { api, seen } = await proven();
    expect((await api()(`${url}/always`)).status).toBe(401);
    expect(seen).toHaveLength(2);
  });

  const stream = () =>
    new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode("order"));
        controller.close();
      },
    });

  it.each<[string, () => Parameters<typeof fetch>]>([
    ["a stream", () => [url, { method: "POST", body: stream(), duplex: "half" } as RequestInit]],
    ["the body of a request", () => [new Request(url, { method: "POST", body: "order" })]],
  ])("sends %s only once", async (_name, call) => {
    const { api, seen } = await proven();
    expect((await api()(...call())).status).toBe(401);
    expect(seen).toHaveLength(1);
  });
});

describe("AProofNeverGoesToAnotherOrigin", () => {
  it("sends neither the token nor a proof there", async () => {
    const seen: Request[] = [];
    const api = authorizedFetch(source, {
      proof: new ZitadelDPoPSender(await fakeSigner()),
      origins: ["https://api.example"],
      fetch: async (input) => {
        seen.push(input as Request);
        return new Response();
      },
    });
    await api("https://evil.example/");
    expect(seen[0]?.headers.get("authorization")).toBeNull();
    expect(seen[0]?.headers.get("dpop")).toBeNull();
  });
});
