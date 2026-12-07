// Routing Middleware probe for the cell POC (Dec 2026): does a `proxy` build
// beside the Go and Next.js services, what does an invocation cost, and does
// a rewrite from it reach a cell service? It matches /__edge/ only
// (vercel.json `proxy.matcher`), so no other request pays for it.
//
// It uses the middleware wire protocol directly (x-middleware-rewrite,
// x-middleware-next), which is what @vercel/functions' rewrite() and next()
// return, so the probe adds no dependency. It is a package of its own outside
// the pnpm workspace (package.json, .npmrc ignore-workspace): the install its
// build runs must stay in this directory, as one in the repository root
// races the services' install of the same node_modules and breaks them.

const cells = new Set(["eu1", "us1"]);

// The cell nearest the Vercel region this middleware runs in, which is the
// region nearest the caller.
const europe = new Set(["arn1", "cdg1", "dub1", "fra1", "lhr1"]);
const nearestCell = () => (europe.has(process.env.VERCEL_REGION ?? "") ? "eu1" : "us1");

export default function proxy(request) {
  const started = performance.now();
  const url = new URL(request.url);
  const rest = url.pathname.slice("/__edge/".length);

  if (rest === "probe") {
    return Response.json(
      { region: process.env.VERCEL_REGION ?? null, now: Date.now() },
      {
        headers: {
          "Cache-Control": "no-store",
          "X-Zitadel-Edge-Ms": (performance.now() - started).toFixed(2),
        },
      },
    );
  }

  // /__near/<path> -> /<nearest cell>/<path>: the cell answers for its own
  // projects and relays the rest once to their cell (internal/cell).
  if (url.pathname.startsWith("/__near/")) {
    const target = new URL(
      `/${nearestCell()}/${url.pathname.slice("/__near/".length)}${url.search}`,
      url,
    );
    return new Response(null, {
      headers: {
        "x-middleware-rewrite": target.toString(),
        "X-Zitadel-Edge-Ms": (performance.now() - started).toFixed(2),
      },
    });
  }

  // /__edge/<cell>/<path> -> /<cell>/<path>, which vercel.json sends to the
  // cell's service.
  const [cell, ...path] = rest.split("/");
  if (cells.has(cell)) {
    const target = new URL(`/${cell}/${path.join("/")}${url.search}`, url);
    return new Response(null, {
      headers: {
        "x-middleware-rewrite": target.toString(),
        "X-Zitadel-Edge-Ms": (performance.now() - started).toFixed(2),
      },
    });
  }

  return new Response(null, { headers: { "x-middleware-next": "1" } });
}
