import { createServices } from "../../src/port/port.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { ZitadelKeySet } from "../../src/jose/keyset.ts";
import { ZitadelFixedClock, fakeSigner } from "../../src/testkit/fakes.ts";

const clock = new ZitadelFixedClock();

const now = () => Math.floor(clock.now().getTime() / 1000);

const jwt = new ZitadelJwt({ clock });

async function setup() {
  const signer = await fakeSigner();
  const time = new ZitadelFixedClock();
  const fetch = vi.fn<typeof globalThis.fetch>(async () =>
    Response.json({ keys: [{ ...signer.publicKey().jwk, kid: "key-1" }] }),
  );
  const set = new ZitadelKeySet("https://a.example/keys", {
    fetch,
    clock: time,
    timeoutMs: 1000,
  });
  return { set, fetch, time };
}

describe("FixedKeySet", () => {
  it("takes the key of a fixed list", async () => {
    const signer = await fakeSigner("a");
    const fixed = () => [signer.publicKey()];
    const token = await jwt.sign({ exp: now() + 10 }, signer);
    await expect(jwt.verify(token, fixed)).resolves.toBeDefined();
    const another = () => [{ ...signer.publicKey(), algorithm: "RS256" }];
    await expect(jwt.verify(token, another)).rejects.toMatchObject({ code: "token_invalid" });
  });
});

describe("KeySetCachesAndLimitsRequests", () => {
  it("caches the keys and limits reads for unknown key IDs", async () => {
    const { set, fetch, time } = await setup();
    await set.keys("key-1");
    await set.keys("key-1");
    await set.keys("other");
    expect(fetch).toHaveBeenCalledTimes(1);
    time.advance(29);
    await set.keys("other");
    expect(fetch).toHaveBeenCalledTimes(1);
    time.advance(2);
    await set.keys("other");
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it.each([
    [599, 1],
    [601, 2],
  ])("reads known keys again %i seconds later: %i reads", async (seconds, reads) => {
    const { set, fetch, time } = await setup();
    await set.keys("key-1");
    time.advance(seconds);
    await set.keys("key-1");
    expect(fetch).toHaveBeenCalledTimes(reads);
  });
});

describe("KeySetFetchesARotatedKeyAfterTheSharedCache", () => {
  it("lets a second key set start without a request", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const services = createServices();
    let requests = 0;
    const counted = {
      ...services,
      fetch: async () => {
        requests += 1;
        return Response.json({ keys: [{ ...jwk, kid: "1" }] });
      },
    };
    await new ZitadelKeySet("https://a.example/keys", counted).keys("1" as never);
    await new ZitadelKeySet("https://a.example/keys", counted).keys("1" as never);
    expect(requests).toBe(1);
  });

  it("is read again from the server for a key that it lacks", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const services = createServices();
    let kid = "old";
    const rotating = { ...services, fetch: async () => Response.json({ keys: [{ ...jwk, kid }] }) };
    await new ZitadelKeySet("https://b.example/keys", rotating).keys("old" as never);
    kid = "new";
    const keys = await new ZitadelKeySet("https://b.example/keys", rotating).keys("new" as never);
    expect(keys.map((key) => key.keyId)).toEqual(["new"]);
  });

  it("reads a rotated key after a cached one", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    let kid = "old";
    const services = {
      ...createServices(),
      fetch: async () => Response.json({ keys: [{ ...jwk, kid }] }),
    };
    const address = "https://c.example/keys";
    await new ZitadelKeySet(address, services).keys("old");
    kid = "new";
    const second = new ZitadelKeySet(address, services);
    await second.keys("old");
    const keys = await second.keys("new");
    expect(keys.map((key) => key.keyId)).toEqual(["new"]);
  });
});

describe("KeySetLoad", () => {
  it("gives server unavailable when the server cannot be reached", async () => {
    const set = new ZitadelKeySet("https://unreachable.example/keys", {
      fetch: () => Promise.reject(new TypeError("fetch failed")),
      clock: new ZitadelFixedClock(),
      timeoutMs: 1000,
    });
    await expect(set.keys()).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("KeySetUnavailable", () => {
  it("keeps the other keys when one entry is null", async () => {
    const { set, fetch } = await setup();
    const key = (await fakeSigner()).publicKey();
    fetch.mockResolvedValue(Response.json({ keys: [null, { ...key.jwk, alg: key.algorithm }] }));
    await expect(set.keys()).resolves.toHaveLength(1);
  });

  it("gives server_unavailable without any key", async () => {
    const { set, fetch } = await setup();
    fetch.mockResolvedValue(new Response(null, { status: 500 }));
    await expect(set.keys()).rejects.toMatchObject({ code: "server_unavailable" });
  });

  it("asks again at once while it has no key", async () => {
    const { set, fetch } = await setup();
    fetch.mockResolvedValueOnce(new Response(null, { status: 500 }));
    await expect(set.keys()).rejects.toMatchObject({ code: "server_unavailable" });
    await expect(set.keys()).resolves.toHaveLength(1);
  });

  it("gives server_unavailable for an unknown key after a failed fetch", async () => {
    const { set, fetch, time } = await setup();
    await set.keys("key-1");
    time.advance(31);
    fetch.mockResolvedValue(new Response(null, { status: 500 }));
    await expect(set.keys("new")).rejects.toMatchObject({ code: "server_unavailable" });
    await expect(set.keys("new")).rejects.toMatchObject({ code: "server_unavailable" });
    await expect(set.keys("key-1")).resolves.toHaveLength(1);
    expect(fetch).toHaveBeenCalledTimes(2);
  });
});

describe("KeySetWaitingOnACachedLoad", () => {
  it("reads the server for a key that the shared cache does not have", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const services = createServices();
    let kids = ["1"];
    let requests = 0;
    const counted = {
      ...services,
      fetch: async () => {
        requests += 1;
        return Response.json({ keys: kids.map((kid) => ({ ...jwk, kid })) });
      },
    };
    const address = "https://d.example/keys";
    await new ZitadelKeySet(address, counted).keys("1");
    kids = ["1", "2"];
    const second = new ZitadelKeySet(address, counted);
    const [, found] = await Promise.all([second.keys("1"), second.keys("2")]);
    expect(found.map((key) => key.keyId)).toEqual(["1", "2"]);
    expect(requests).toBe(2);
  });
});

describe("KeySetAnswerWithoutAUsableKey", () => {
  const bodies = async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const encryption = { keys: [{ ...jwk, use: "enc" }, { kty: "new" }] };
    return [{ keys: [] }, {}, encryption, { keys: [{ ...jwk, key_ops: ["sign"] }] }];
  };

  async function served() {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const good = { keys: [{ ...jwk, kid: "key-1" }] };
    const answer = { body: good as object };
    const services = createServices();
    const time = new ZitadelFixedClock();
    const fetch = vi.fn<typeof globalThis.fetch>(async () => Response.json(answer.body));
    const address = "https://empty.example/keys";
    const set = new ZitadelKeySet(address, { ...services, fetch, clock: time });
    const stored = () => services.cache.get(`zitadel:keys:${address}`);
    return { set, fetch, time, answer, good, stored, cache: services.cache, address };
  }

  it("skips a key whose key_ops lacks verify", async () => {
    const { set, answer } = await served();
    const { jwk } = (await fakeSigner()).publicKey();
    const { key_ops: _ops, ...plain } = jwk;
    answer.body = {
      keys: [
        { ...plain, kid: "no", key_ops: ["sign"] },
        { ...plain, kid: "yes", key_ops: ["verify"] },
        { ...plain, kid: "plain" },
      ],
    };
    const found = await set.keys();
    expect(found.map((key) => key.keyId)).toEqual(["yes", "plain"]);
  });

  it("keeps the keys and the shared cache", async () => {
    for (const body of await bodies()) {
      const { set, fetch, time, answer, stored } = await served();
      await set.keys("key-1");
      const before = await stored();
      answer.body = body;
      time.advance(31);
      await expect(set.keys("new")).rejects.toMatchObject({ code: "server_unavailable" });
      await expect(set.keys("new")).rejects.toMatchObject({ code: "server_unavailable" });
      await expect(set.keys("key-1")).resolves.toHaveLength(1);
      await expect(stored()).resolves.toBe(before);
      expect(fetch).toHaveBeenCalledTimes(2);
    }
  });

  it("fails the first load and caches nothing", async () => {
    for (const body of await bodies()) {
      const { set, answer, stored } = await served();
      answer.body = body;
      await expect(set.keys()).rejects.toMatchObject({ code: "server_unavailable" });
      await expect(stored()).resolves.toBeUndefined();
    }
  });

  it("reads the server when the shared cache holds such a body", async () => {
    for (const body of await bodies()) {
      const { set, fetch, cache, address } = await served();
      await cache.put(`zitadel:keys:${address}`, JSON.stringify(body), 60);
      await expect(set.keys()).resolves.toHaveLength(1);
      expect(fetch).toHaveBeenCalledTimes(1);
    }
  });
});

describe("KeySetMaximumAge", () => {
  it("uses the keys for 24 hours after their fetch, also from the shared cache", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    let down = false;
    const fetch = async () =>
      down ? new Response(null, { status: 500 }) : Response.json({ keys: [{ ...jwk, kid: "1" }] });
    const time = new ZitadelFixedClock();
    const services = { ...createServices(), fetch, clock: time };
    const address = "https://old.example/keys";
    const first = new ZitadelKeySet(address, services);
    await first.keys("1");
    down = true;
    time.advance(82_800);
    const second = new ZitadelKeySet(address, services);
    await expect(second.keys("1")).resolves.toHaveLength(1);
    time.advance(3599);
    await expect(first.keys("1")).resolves.toHaveLength(1);
    time.advance(2);
    await expect(first.keys("1")).rejects.toMatchObject({ code: "server_unavailable" });
    await expect(second.keys("1")).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("KeySetWithAFailingCache", () => {
  it("reads the keys from the server", async () => {
    const signer = await fakeSigner("key-1");
    const down = async () => Promise.reject(new Error("down"));
    const set = new ZitadelKeySet("https://a.example/keys", {
      fetch: async () => Response.json({ keys: [{ ...signer.publicKey().jwk, kid: "key-1" }] }),
      clock: new ZitadelFixedClock(),
      timeoutMs: 1000,
      cache: { get: down, put: down, addIfAbsent: down, addWithinLimit: down },
    });
    await expect(set.keys("key-1")).resolves.toHaveLength(1);
  });
});
