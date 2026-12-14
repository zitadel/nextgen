import assert from "node:assert/strict";
import test from "node:test";
import { route } from "./routes.mjs";
import { site } from "./sites.mjs";

const base = "https://example.workers.dev";
const pages = Object.fromEntries(
  ["/", "/docs", "/404", "/docs/404"].map((path) => [
    path,
    [`/__pages${path}.html`, "script-src 'sha256-page'"],
  ]),
);
const manifest = {
  pages,
  assets: { "/docs/index.md": true, "/docs/mock-service-worker.js": true },
  moved: { "/docs/old": "/docs/new" },
};
const ASSETS = { fetch: async (req) => new Response(new URL(req.url).pathname) };
const get = (path, accept = "text/html") =>
  site(new Request(base + path, { headers: { accept } }), { ASSETS }, manifest);

test("only previews serve the website at the root", async () => {
  assert.deepEqual(route("/", true), {});
  assert.equal(route("/").redirect, "/console/");
  assert.deepEqual(route("/console", true), { redirect: "/console/", status: 308 });
  assert.deepEqual(route("/ui/console/claim", true), { redirect: "/console/claim", status: 307 });
  assert.equal(route("/console/", true).asset, "/console/index.html");
  assert.equal(route("/console/runtime.json", true).api, true);
  assert.equal((await get("/")).status, 200);
});

test("HTML and Markdown share a URL and 404s keep the right site's script hashes", async () => {
  const html = await get("/docs/");
  assert.equal(html.headers.get("vary"), "Accept");
  assert.equal(html.headers.get("content-security-policy"), pages["/docs"][1]);
  const markdown = await get("/docs", "text/markdown");
  assert.equal(markdown.headers.get("vary"), "Accept");
  assert.match(markdown.headers.get("content-type"), /^text\/markdown/);
  assert.equal(await markdown.text(), await (await get("/docs/index.md")).text());
  for (const path of ["/__pages/docs.html", "/docs/missing", "/missing"]) {
    const result = await get(path);
    const key = path.startsWith("/docs/") ? "/docs/404" : "/404";
    assert.equal(result.status, 404);
    assert.equal(await result.text(), pages[key][0]);
    assert.equal(result.headers.get("content-security-policy"), pages[key][1]);
  }
  const moved = await get("/docs/old.md?x=1");
  assert.equal(moved.status, 308);
  assert.equal(moved.headers.get("location"), `${base}/docs/new.md?x=1`);
  const msw = await get("/docs/mock-service-worker.js", "text/plain");
  assert.equal(msw.headers.get("service-worker-allowed"), "/docs/");
});

test("the private binding sees only docs API requests and protocol headers", async () => {
  const DOCS = {
    fetch: async (url, init) => {
      assert.equal(url, `${base}/docs/api/mcp?test`);
      assert.equal(init.method, "POST");
      assert.deepEqual(
        [...init.headers.keys()],
        ["accept", "content-type", "mcp-protocol-version"],
      );
      assert.equal(await new Response(init.body).text(), "{}");
      return new Response("ok", { headers: { "set-cookie": "test=1" } });
    },
  };
  const req = new Request(`${base}/docs/api/mcp?test`, {
    method: "POST",
    body: "{}",
    headers: {
      Cookie: "session=private",
      Authorization: "Bearer test",
      "Cf-Access-Jwt-Assertion": "test",
      "Mcp-Protocol-Version": "test",
      "Content-Type": "application/json",
      Accept: "application/json",
    },
  });
  const res = await site(req, { DOCS }, manifest);
  assert.equal(await res.text(), "ok");
  assert.equal(res.headers.has("set-cookie"), false);
  assert.equal(res.headers.get("cache-control"), "no-store");
  assert.equal((await get("/docs/api/feedback")).status, 405);
  assert.equal((await get("/docs/api/other")).status, 404);
});
