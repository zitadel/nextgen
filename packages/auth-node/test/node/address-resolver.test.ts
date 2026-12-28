import dns from "node:dns";
import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { checkedFetch, isPrivateAddress, resolveHost } from "../../src/node/address-resolver.ts";

let server: Server;
let port: number;
let requests: string[];

beforeAll(async () => {
  server = createServer((request, response) => {
    const chunks: Buffer[] = [];
    request.on("data", (chunk: Buffer) => chunks.push(chunk));
    request.on("end", () => {
      requests.push(request.url as string);
      if (request.url === "/odd") {
        response.writeHead(999).end();
      } else if (request.url === "/empty") {
        response.writeHead(204).end();
      } else if (request.url === "/moved") {
        response.writeHead(302, { location: "/x" }).end();
      } else if (request.url !== "/slow") {
        response.writeHead(200, { "set-cookie": ["a=1", "b=2"] });
        response.end(`${request.method} ${Buffer.concat(chunks).toString()}`);
      }
    });
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  port = (server.address() as AddressInfo).port;
});

afterAll(() => {
  server.closeAllConnections();
  server.close();
});

beforeEach(() => {
  requests = [];
  // Every name of these tests points at the local server.
  vi.spyOn(dns, "lookup").mockImplementation(((
    _host: string,
    _options: unknown,
    callback: (error: null, found: readonly object[]) => void,
  ) => callback(null, [{ address: "127.0.0.1", family: 4 }])) as typeof dns.lookup);
});

afterEach(() => vi.restoreAllMocks());

const shared = {
  private: [
    "0.0.0.0",
    "0.1.2.3",
    "10.0.0.1",
    "100.64.0.1",
    "100.100.100.200",
    "127.0.0.1",
    "169.254.169.254",
    "172.16.0.1",
    "192.0.0.192",
    "192.0.2.1",
    "192.88.99.1",
    "192.168.1.1",
    "198.18.0.1",
    "198.19.255.1",
    "198.51.100.1",
    "203.0.113.1",
    "224.0.0.1",
    "240.0.0.1",
    "255.255.255.255",
    "::",
    "::1",
    "::127.0.0.1",
    "::ffff:127.0.0.1",
    "64:ff9b::a9fe:a9fe",
    "64:ff9b:1::a00:1",
    "100::1",
    "2001::1",
    "2001:db8::1",
    "2002:7f00:1::",
    "3fff::1",
    "fc00::1",
    "fd00::1",
    "fe80::1",
    "fec0::1",
    "ff02::1",
  ],
  public: [
    "1.1.1.1",
    "8.8.8.8",
    "100.128.0.1",
    "193.0.0.1",
    "2001:4860:4860::8888",
    "2606:4700:4700::1111",
  ],
} as { private: string[]; public: string[] };

describe("isPrivateAddress", () => {
  it.each(shared.private)("refuses the shared address %s", (address) => {
    expect(isPrivateAddress(address)).toBe(true);
  });

  it.each(shared.public)("allows the shared address %s", (address) => {
    expect(isPrivateAddress(address)).toBe(false);
  });

  it.each(["127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "::ffff:7f00:1"])(
    "refuses %s",
    (address) => {
      expect(isPrivateAddress(address)).toBe(true);
    },
  );

  it.each([
    "::7f00:1",
    "0:0:0:0:0:ffff:127.0.0.1",
    "64:ff9b::7f00:1",
    "64:ff9b:1::a00:1",
    "2002:7f00:1::",
    "2001:0:4136:e378::1",
    "2001:db8::1",
    "3fff::1",
    "fec0::1",
    "ff02::1",
    "100::1",
    "192.0.0.192",
    "192.0.2.1",
    "192.88.99.1",
    "198.18.0.1",
    "198.19.255.255",
    "198.51.100.1",
    "203.0.113.1",
    "224.0.0.1",
    "240.0.0.1",
    "255.255.255.255",
    "not an address",
    "fe80::1%en0",
  ])("refuses the special address %s", (address) => {
    expect(isPrivateAddress(address)).toBe(true);
  });

  it.each(["93.184.216.34", "172.32.0.1", "2606:4700::1111"])("takes %s", (address) => {
    expect(isPrivateAddress(address)).toBe(false);
  });
});

describe("resolveHost", () => {
  it("gives the addresses of a host", async () => {
    await expect(resolveHost("127.0.0.1")).resolves.toEqual(["127.0.0.1"]);
  });
});

describe("checkedFetch", () => {
  const address = (path: string) => `http://rebind.test:${port}${path}`;
  const open = () => checkedFetch(() => false) as typeof fetch;

  it("refuses the private address at connect time, and sends nothing", async () => {
    const send = checkedFetch() as typeof fetch;
    await expect(
      send(address("/token"), { headers: { authorization: "Bearer secret" } }),
    ).rejects.toMatchObject({ code: "server_refused" });
    expect(requests).toEqual([]);
  });

  it("sends the body and gives the answer", async () => {
    const response = await open()(address("/x"), { method: "POST", body: "hello" });
    expect(response.headers.getSetCookie()).toEqual(["a=1", "b=2"]);
    await expect(response.text()).resolves.toBe("POST hello");
  });

  it("gives no body where there is none, and follows no redirect", async () => {
    expect((await open()(address("/empty"))).body).toBeNull();
    const moved = await open()(address("/moved"));
    expect(moved.status).toBe(302);
    await moved.body?.cancel();
    expect(requests).toEqual(["/empty", "/moved"]);
  });

  it("rejects an answer with a status outside the standard", async () => {
    await expect(open()(address("/odd"))).rejects.toBeInstanceOf(RangeError);
  });

  it("stops with the reason of the signal", async () => {
    const signal = AbortSignal.timeout(50);
    await expect(open()(address("/slow"), { signal })).rejects.toMatchObject({
      name: "TimeoutError",
    });
  });
});
