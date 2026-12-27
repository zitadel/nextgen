import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { fakeUser } from "../../src/testkit/fakes.ts";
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
