import { API_PREFIX } from "@zitadel/api/runtime/base-url";

import { SIGN_IN_OPERATIONS, SIGN_IN_PREFIX } from "./contract";
import { passProtection, zitadelServer } from "./zitadel";

/** A BotID verdict, as `checkBotId()` answers it. */
export interface BotVerdict {
  isBot: boolean;
  isVerifiedBot: boolean;
}

/** The verdict a deployment off Vercel answers: a person, since BotID is Vercel's. */
const NO_BOT_CHECK: BotVerdict = { isBot: false, isVerifiedBot: false };

/**
 * BotID's check on Vercel only. BotID answers only inside a Vercel Function,
 * so off Vercel, in a container (NEXTGEN_ENV set, deploy/cloud/), it would
 * refuse every sign-in. There the load balancer's Cloud Armor policy
 * throttles each address instead.
 */
export function botCheck(check: () => Promise<BotVerdict>): () => Promise<BotVerdict> {
  if (process.env.NEXTGEN_ENV) return async () => NO_BOT_CHECK;
  return check;
}

/** `SIGN_IN_OPERATIONS` as patterns: a `*` stands for one segment. */
const SIGN_IN_PATHS = SIGN_IN_OPERATIONS.map(
  (operation) => new RegExp(`^${operation.replaceAll("*", "[^/]+")}$`),
);

/**
 * Whether the call is one of `SIGN_IN_OPERATIONS`, with or without the API
 * prefix. Everything else under the prefix (sessions, CSRF) passes unchecked.
 */
export function isSignInCall(method: string, path: string): boolean {
  if (method !== "POST") return false;
  const operation = path.startsWith(`${API_PREFIX}/`) ? path.slice(API_PREFIX.length) : path;
  return SIGN_IN_PATHS.some((call) => call.test(operation));
}

/**
 * A path as the widget spells it: segments of unreserved characters, none
 * empty, no trailing slash. Every path of the API fits, ids included. The
 * server routes the path it decodes, so `/platform/%73ign_ins` is its
 * `/platform/sign_ins`; any other spelling is refused before `isSignInCall`
 * reads it, never guessed at.
 */
const PLAIN_PATH = /^(\/[A-Za-z0-9._~-]+)+$/;

/**
 * Whether the server's API answers the path. The widget calls nothing else
 * (`apiBaseUrl`), and the server's origin is every other service's too: an
 * open path would fetch the docs, the website or these functions again, each
 * `/cloud/zitadel` in it one more invocation, with a preview's bypass secret.
 */
export function isApiPath(path: string): boolean {
  return (
    PLAIN_PATH.test(path) &&
    path.startsWith(`${API_PREFIX}/`) &&
    // `new URL` resolves these, which would lead out of the prefix again. A
    // request's own URL arrives resolved; this holds for any other caller.
    !path.split("/").some((segment) => segment === "." || segment === "..")
  );
}

/** Headers that describe one hop, never the request itself. */
const HOP_HEADERS = [
  "connection",
  "content-length",
  "host",
  "keep-alive",
  "proxy-connection",
  "te",
  "trailer",
  "transfer-encoding",
  "upgrade",
];

/**
 * One of the sign-in widget's calls, forwarded to the Zitadel server
 * (`zitadelServer`) with its cookies, `Origin` and body (root ADR 084 §5),
 * after BotID's check for a call that signs somebody in or up. The server sees the request the widget
 * made, so the session cookie it sets reaches the browser unchanged.
 *
 * A bad verdict is refused until the server reads ADR 019's risk signal;
 * then the verdict travels as that header and nothing is refused here.
 */
export async function forwardSignIn(
  request: Request,
  verdict: () => Promise<BotVerdict>,
  server = zitadelServer(request),
): Promise<Response> {
  const url = new URL(request.url);
  const path = url.pathname.slice(SIGN_IN_PREFIX.length) || "/";
  if (!isApiPath(path)) {
    // The server's own answer to a path it does not serve (ADR 076).
    return Response.json(
      { code: "req.not_found", message: "No API operation matches this path." },
      { status: 404 },
    );
  }
  if (isSignInCall(request.method, path)) {
    const { isBot, isVerifiedBot } = await verdict();
    if (isBot && !isVerifiedBot) {
      // The server's own error envelope (root ADR 030), so the widget shows it
      // as it shows a refused step.
      return Response.json(
        { code: "auth.bot_suspected", message: "This browser could not be verified. Try again." },
        { status: 403 },
      );
    }
  }
  const headers = passProtection(new Headers(request.headers));
  for (const name of HOP_HEADERS) headers.delete(name);
  const answer = await fetch(new URL(`${path}${url.search}`, server), {
    method: request.method,
    headers,
    body:
      request.method === "GET" || request.method === "HEAD"
        ? undefined
        : await request.arrayBuffer(),
    redirect: "manual",
  });
  const out = new Headers(answer.headers);
  // fetch decoded the body, so its encoding and length no longer apply.
  out.delete("content-encoding");
  out.delete("content-length");
  return new Response(answer.body, { status: answer.status, headers: out });
}
