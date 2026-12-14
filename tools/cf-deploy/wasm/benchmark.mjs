// Local runner only. Fresh browser state per journey, one preview host, no saved credentials.
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
const { chromium } = createRequire(new URL("../../../e2e/package.json", import.meta.url))(
  "@playwright/test",
);
const base = "https://nextgen-cf-pr-4022.zitadel.workers.dev";
const user = JSON.parse(readFileSync(process.env.PREVIEW_ADMIN_FILE));
const token = readFileSync(process.env.BENCHMARK_TOKEN_FILE, "utf8").trim();
const [sha, ...modes] = process.argv.slice(2);
if (
  !/^[a-f0-9]{40}$/.test(sha) ||
  !/^[a-f0-9]{64}$/.test(token) ||
  !modes.length ||
  modes.some((m) => !["container", "wasm", "hyperdrive", "durable"].includes(m))
)
  throw Error("Expected a release SHA and engine names");
const browser = await chromium.launch({ headless: true });
try {
  for (const mode of modes) {
    const wasm = mode !== "container";
    const ctx = await browser.newContext();
    if (wasm)
      await ctx.addCookies([
        {
          name: "__Host-ng4022",
          value: mode === "hyperdrive" ? `hd.${token}` : mode === "durable" ? `do.${token}` : token,
          url: `${base}/`,
          secure: true,
          httpOnly: true,
          sameSite: "Strict",
        },
      ]);
    await ctx.route("**/*", (r) =>
      new URL(r.request().url()).origin === base ? r.continue() : r.abort(),
    );
    const page = await ctx.newPage();
    page.setDefaultTimeout(50000);
    let stage = "start";
    const rows = [];
    page.on("response", (r) => {
      const path = new URL(r.url()).pathname;
      if (path.startsWith("/api/") || path === "/console/runtime.json")
        rows.push([
          r,
          path.replace(/^\/api\/v1\//, "").replace(/^flows\/[^/]+\/submit$/, "submit"),
        ]);
    });
    async function metrics() {
      const out = [];
      for (const [r, path] of rows) {
        const t = r.request().timing();
        const h = r.headers();
        out.push([
          [
            "flows",
            "submit",
            "sessions/exchange",
            "sessions/me",
            "users/me/projects",
            "/console/runtime.json",
          ].includes(path)
            ? path
            : "other",
          r.request().method(),
          r.status(),
          Math.round(t.responseEnd),
          h["x-nextgen-engine"] || "container",
          h["cf-ray"]?.split("-").at(-1),
          h["cf-placement"],
          h["x-nextgen-wasm-error"],
          (h["x-nextgen-wasm-timing"] || h["server-timing"])
            ?.match(/(?:boot|tcp|pg|hash|hash_failed|queue);dur=[0-9.]+/g)
            ?.join(", "),
          Number(h["x-nextgen-wasm-memory"]) || null,
          h["x-nextgen-trace"] || null,
          h["x-nextgen-span"] || null,
          Number(h["x-nextgen-wall"]) || null,
          h["x-nextgen-wasm-pool"] || null,
        ]);
      }
      return out;
    }
    try {
      const start = Date.now();
      const res = await page.goto(`${base}/console/`, {
        timeout: 65000,
        waitUntil: "domcontentloaded",
      });
      if (!res.ok() || !res.headers()["x-nextgen-release"]?.startsWith(`${sha}-`))
        throw Error("stale");
      stage = "identifier";
      const email = page
        .getByLabel("Email", { exact: true })
        .or(page.locator("input[type=email]"))
        .first();
      await email.waitFor({ state: "visible" });
      if (new URL(page.url()).origin !== base) throw Error("origin");
      if (
        !rows.length ||
        rows.some(
          ([r]) =>
            (r.headers()["x-nextgen-engine"] || "container") !== mode ||
            r.headers()["x-nextgen-service-release"] !== res.headers()["x-nextgen-release"],
        )
      )
        throw Error("wrong API");
      const form = Date.now();
      await email.fill(user.email);
      await page.getByRole("button", { name: "Continue", exact: true }).click();
      stage = "password";
      const password = page.locator("input[type=password]").first();
      await password.waitFor({ state: "visible" });
      if (new URL(page.url()).origin !== base) throw Error("origin");
      await password.fill(user.password);
      await page.getByRole("button", { name: "Sign in", exact: true }).click();
      stage = "projects";
      const account = page.getByRole("button", { name: /^Account:/ });
      await account.waitFor({ state: "visible" });
      const ui = Date.now();
      const ok = await page.evaluate(async () => {
        const r = await fetch("/api/v1/users/me/projects", { redirect: "manual" });
        await r.arrayBuffer();
        return r.status === 200;
      });
      if (!ok) throw Error("no projects");
      const end = Date.now();
      const requests = await metrics();
      const steps = requests.filter(
        (r) => r[1] === "POST" && ["flows", "submit", "sessions/exchange"].includes(r[0]),
      );
      if (
        steps.map((r) => r[0]).join(",") !== "flows,submit,submit,sessions/exchange" ||
        steps.some((r) => r[2] >= 300 || r[3] < 0 || r[4] !== mode) ||
        requests.some((r) => r[4] !== mode)
      )
        throw Error("flow or routing");
      stage = "signout";
      await account.click();
      await page.getByRole("menuitem", { name: "Log out" }).click();
      await email.waitFor({ state: "visible" });
      console.log(
        JSON.stringify({
          mode,
          start,
          release: res.headers()["x-nextgen-release"],
          form: form - start,
          ui: ui - start,
          projects: end - start,
          post: steps.map((r) => r[3]),
          server: steps.every((r) => r[10] && r[11] && r[12])
            ? steps.reduce((s, r) => s + r[12], 0)
            : null,
          sum: steps.reduce((s, r) => s + r[3], 0),
          requests,
          logout: true,
        }),
      );
    } catch (e) {
      console.log(
        JSON.stringify({ failed: stage, mode, requests: await metrics(), error: e.name }),
      );
      process.exitCode = 1;
      break;
    } finally {
      await ctx.close();
    }
  }
} finally {
  await browser.close();
}
