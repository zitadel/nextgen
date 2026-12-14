// Disposable PGX-PREVIEW-2 runner. Output is numeric measurements, trace IDs
// and fixed labels only. Never log a Playwright error or a full request.
import { createRequire } from "node:module";
import { readFileSync } from "node:fs";
const { chromium } = createRequire(
  process.env.PW_PACKAGE || new URL("../e2e/package.json", import.meta.url),
)("@playwright/test");
const pr = process.env.PR;
if (
  pr !== "4027" ||
  !/^\d+$/.test(pr) ||
  !/^[a-f0-9]{40}$/.test(process.env.TRIAL_SHA) ||
  !process.env.CF_ACCESS_CLIENT_ID ||
  !process.env.CF_ACCESS_CLIENT_SECRET
)
  throw Error("preview scope");
const cf = true;
const origin = `https://nextgen-cf-pr-${pr}.zitadel.workers.dev`;
const account = JSON.parse(readFileSync(process.env.PREVIEW_ADMIN_FILE));
const wasmKey = cf ? readFileSync(process.env.BENCHMARK_TOKEN_FILE, "utf8").trim() : "";
const access = cf
  ? {
      "CF-Access-Client-Id": process.env.CF_ACCESS_CLIENT_ID,
      "CF-Access-Client-Secret": process.env.CF_ACCESS_CLIENT_SECRET,
    }
  : {};
const browser = await chromium.launch({ headless: true });
const report = (row) => console.log(`PGXRESULT ${JSON.stringify(row)}`);
const safe = (v, pattern) => (pattern.test(v || "") ? v : null);
if (!/^[a-f0-9]{64}$/.test(wasmKey)) throw Error("gate");
const read = async (engine, mode, pair) => {
  const ctx = await browser.newContext({ serviceWorkers: "block" });
  let stage = "open",
    status = 0,
    steps = [],
    logout = false,
    project = false,
    signed = false,
    boot = 0;
  const start = Date.now();
  try {
    await ctx.addCookies([
      {
        name: `__Host-ng${pr}`,
        value: (engine === "hyperdrive" ? "hd." : "") + wasmKey,
        url: `${origin}/`,
        httpOnly: true,
        secure: true,
        sameSite: "Strict",
      },
    ]);
    await ctx.route("**/*", async (route) => {
      const req = route.request();
      if (new URL(req.url()).origin !== origin) return route.abort();
      const headers = { ...req.headers(), ...access, "X-Pgx-Mode": mode };
      return route.continue({ headers });
    });
    const page = await ctx.newPage();
    page.setDefaultTimeout(42000);
    let collect = true;
    page.on("response", (r) => {
      if (!collect) return;
      const path = new URL(r.url()).pathname,
        h = r.headers();
      const timings = h["x-nextgen-wasm-timing"] || "";
      if (timings.includes("boot;")) boot++;
      if (r.request().method() !== "POST") return;
      const op =
        path === "/api/v1/flows"
          ? "start"
          : /^\/api\/v1\/flows\/[^/]+\/submit$/.test(path)
            ? "submit"
            : path === "/api/v1/sessions/exchange"
              ? "exchange"
              : null;
      if (!op) return;
      const stats = {};
      try {
        const x = JSON.parse(h["x-trial-phases"]);
        for (const k of [
          "before",
          "handled",
          "reset",
          "pack",
          "reply",
          "close",
          "pooled",
          "sockets",
        ])
          if (Number.isSafeInteger(x[k])) stats[k] = x[k];
      } catch {}
      try {
        const x = JSON.parse(h["x-pgx-trace"]);
        for (const key of [
          "q",
          "qn",
          "qerr",
          "prep",
          "prepn",
          "preperr",
          "tx",
          "txn",
          "acq",
          "acqn",
          "conn",
          "connn",
          "connerr",
          "verify",
          "verifyn",
          "upgrade",
          "app",
          "exec",
          "cache_describe",
          "unmarked",
          "cold",
          "ready",
          "guard",
          "guardn",
          "acqerr",
          "readn",
          "flushn",
          "readus",
          "flushus",
          "readbytes",
          "flushbytes",
          "initreadn",
          "initflushn",
          "initreadus",
          "initflushus",
          "initreadbytes",
          "initflushbytes",
        ]) {
          if (Number.isSafeInteger(x[key])) stats[key] = x[key];
        }
      } catch {}
      steps.push({
        op,
        status: r.status(),
        engine: h["x-nextgen-engine"] === engine ? engine : "unexpected",
        ...stats,
        wall: Number(h["x-nextgen-wall"]) || null,
        trace: safe(h["x-nextgen-trace"], /^[a-f0-9]{32}$/),
        span: safe(h["x-nextgen-span"], /^[a-f0-9]{16}$/),
        placement: safe(h["cf-placement"], /^[a-zA-Z0-9_+.-]{1,60}$/),
        colo: safe(h["cf-ray"]?.split("-").at(-1), /^[A-Z]{3}$/),
        pg: Number(timings.match(/pg;dur=(\d+)/)?.[1]) || null,
        hash: Number(timings.match(/hash;dur=(\d+)/)?.[1]) || null,
        boot: timings.includes("boot;"),
      });
    });
    const res = await page.goto(`${origin}/console/`, {
      waitUntil: "domcontentloaded",
      timeout: 60000,
    });
    status = res.status();
    if (
      !res.ok() ||
      new URL(page.url()).origin !== origin ||
      (cf && !res.headers()["x-nextgen-release"]?.startsWith(`${process.env.TRIAL_SHA}-`))
    )
      throw Error();
    stage = "email";
    const email = page
      .getByLabel("Email", { exact: true })
      .or(page.locator("input[type=email]"))
      .first();
    await email.waitFor({ state: "visible" });
    if (new URL(page.url()).origin !== origin) throw Error();
    await email.fill(account.email);
    await page.getByRole("button", { name: "Continue", exact: true }).click();
    stage = "password";
    const password = page.locator("input[type=password]").first();
    await password.waitFor({ state: "visible" });
    if (new URL(page.url()).origin !== origin) throw Error();
    await password.fill(account.password);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    stage = "account";
    const menu = page.getByRole("button", { name: /^Account:/ });
    await menu.waitFor({ state: "visible" });
    signed = true;
    collect = false;
    stage = "project";
    const check = () =>
      page.evaluate(async () => {
        const res = await fetch("/api/v1/users/me/projects", {
          redirect: "manual",
          cache: "no-store",
        });
        await res.arrayBuffer();
        return res.status;
      });
    project = (await check()) === 200;
    stage = "logout";
    await menu.click();
    await page.getByRole("menuitem", { name: "Log out" }).click();
    await email.waitFor({ state: "visible" });
    logout = (await check()) === 401;
    stage = "validation";
    if (
      !project ||
      !logout ||
      steps.map((s) => s.op).join(",") !== "start,submit,submit,exchange" ||
      steps.some(
        (s, i) =>
          s.status !== [201, 200, 200, 200][i] ||
          s.engine !== engine ||
          !(s[mode] > 0) ||
          !s.app ||
          !!s.unmarked ||
          s.pooled !== Number(engine === "hyperdrive") ||
          !s.sockets ||
          s.close === undefined ||
          (!s.boot &&
            (!s.flushn || !s.readn || !s.ready || (engine === "hyperdrive" && !s.guardn))) ||
          (mode === "exec" && s.prepn > 0) ||
          s[mode === "exec" ? "cache_describe" : "exec"] > 0 ||
          (cf && !(s.wall && s.trace && s.span)),
      ) ||
      !steps[2].verifyn
    )
      throw Error();
    stage = "ok";
  } catch {
  } finally {
    await ctx.close();
  }
  report({ engine, mode, pair, start, stage, status, signed, project, logout, boot, steps });
  return stage === "ok";
};
try {
  // Williams design. In the final two groups reverse the whole order.
  const treatments = [
    ["wasm", "cache_describe"],
    ["wasm", "exec"],
    ["hyperdrive", "cache_describe"],
    ["hyperdrive", "exec"],
  ];
  const orders = [
    [0, 1, 3, 2],
    [1, 2, 0, 3],
    [2, 3, 1, 0],
    [3, 0, 2, 1],
  ];
  experiment: for (let pair = 0; pair <= 30; pair++) {
    const order = pair === 0 ? [0, 1, 2, 3] : pair === 30 ? orders[2] : orders[(pair - 1) % 4];
    for (const idx of order) {
      const [engine, mode] = treatments[idx];
      const ok = await read(engine, mode, pair);
      if (!ok) {
        process.exitCode = 1;
        break experiment;
      }
    }
  }
} finally {
  await browser.close();
}
