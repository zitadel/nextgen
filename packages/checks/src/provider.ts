import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import type { CheckTarget } from "./login";

/**
 * The way to a provider and back without a browser: follows `authorize` to the
 * stand-in, which answers at once, and hands its answer to the server's
 * callback.
 *
 * @param cookie - What binds the answer to the browser that left. The server
 *   takes the answer from no other.
 */
export async function visitProvider(
  target: CheckTarget,
  slug: string,
  authorize: string,
  cookie: string,
): Promise<Response> {
  const atProvider = await fetch(authorize, { redirect: "manual", signal: target.signal });
  const callback = new URL(atProvider.headers.get("location") ?? "");
  // The redirect URI is the app's `/__nextgen/idp/<slug>/callback`; the app
  // proxies it to the server's own path, which the check calls directly.
  const upstream = new URL(
    `${apiBaseUrl(target.baseUrl).replace(/\/api\/v1$/, "")}/idp/${slug}/callback`,
  );
  upstream.search = callback.search;
  const returned = await fetch(upstream, {
    redirect: "manual",
    headers: { cookie, origin: target.origin },
    signal: target.signal,
  });
  if (returned.status >= 400) {
    throw new Error(`the ${slug} callback answered ${returned.status}`);
  }
  return returned;
}
