/**
 * An app that draws its own login, for the checks to walk in a browser. It
 * asks Zitadel what comes next and draws that as plain pages, with words of
 * its own: no component and no SDK, as an app somebody wrote for themselves.
 * Its pages hold what real ones do beside the login: a search, a newsletter, a
 * bait for bots, and a button that takes a moment before it can be pressed.
 *
 * Its argument leaves in a mistake such an app can have, for the tests to find:
 *
 * - `forgets`: does not keep the session it gets;
 * - `trusts`: takes people for who they say they are, before any proof;
 * - `early`: lets people in after the password, without the second factor;
 * - `silent`: says nothing when Zitadel refuses somebody;
 * - `crashes`: answers with an error page when Zitadel refuses somebody;
 * - `busy`: takes nobody's sign-up because of the many before it;
 * - `loading`, `failing`, `missing`: its sign-up page never comes up;
 * - `halfway`: closes sign-up to passwords, and still takes passkeys;
 * - `unavailable`, `mails`: its sign-up goes no further, for a reason that does not say
 *   that it is closed;
 * - `disowns`: has Zitadel sign people in, and then says that they may not.
 */
import { pbkdf2Sync, randomUUID } from "node:crypto";
import { createServer } from "node:http";

const { PORT, ZITADEL_URL, ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET } = process.env;
const [, , mistake] = process.argv;
const origin = `http://localhost:${PORT}`;
const project = `${ZITADEL_URL}/api/v1/projects/${ZITADEL_PROJECT_ID}`;

/** What the app knows about each browser, by its cookie. */
const visitors = new Map();

const LABELS = { email: "Email", password: "Password", given_name: "First name" };
const TITLES = { login: "Sign in", register: "Create your account" };
const WORDS = {
  submit: "Continue",
  passkey: "Use your passkey",
  passkey_register: "Create a passkey",
  skip: "Not now",
  email_fallback: "Use email instead",
};
const REFUSALS = {
  "error.invalid_credentials": "That email or password is not right.",
  "error.unmet_authentication_requirements": "You need a second way to prove it is you.",
};

/** What there is in place of the sign-up page when it does not come up. */
const NO_SIGN_UP = {
  busy: { status: 429, page: "<h1>Slow down</h1><p>That is all we take for now.</p>" },
  loading: { page: "<h1>Loading…</h1>" },
  failing: { page: "<h1>Something went wrong</h1><p>Try again later.</p>" },
  missing: { status: 404, page: "<h1>Not found</h1>" },
};

/** What a sign-up form that goes no further says. */
const NO_FURTHER = {
  halfway: "Password registration is disabled.",
  unavailable: "Service unavailable.",
  mails: "Check your email to finish creating an account.",
};

/** Call Zitadel for a visitor, with the cookies it set for them. */
async function call(visitor, method, url, body) {
  const response = await fetch(url, {
    method,
    redirect: "manual",
    headers: {
      "content-type": "application/json",
      authorization: `Bearer ${ZITADEL_PROJECT_SECRET}`,
      origin,
      cookie: [...visitor.cookies].map(([name, value]) => `${name}=${value}`).join("; "),
    },
    body: body && JSON.stringify(body),
  });
  for (const cookie of response.headers.getSetCookie()) {
    const [, name, value] = /^([^=]+)=([^;]*)/.exec(cookie);
    if (name.startsWith("_zflow_") && value) {
      for (const old of visitor.cookies.keys()) {
        if (old.startsWith("_zflow_")) visitor.cookies.delete(old);
      }
    }
    if (value) visitor.cookies.set(name, value);
    else visitor.cookies.delete(name);
  }
  const answer = await response.json().catch(() => ({}));
  if (!response.ok && !answer.step && response.status !== 302 && response.status !== 303) {
    const error = new Error(
      `${method} ${new URL(url).pathname.split("/").at(-1)}: ${answer.message}`,
    );
    throw Object.assign(error, { status: response.status });
  }
  return answer;
}

/** Take the visitor on to whatever Zitadel says is next. */
async function goOn(visitor, flow) {
  const before = visitor.flow;
  visitor.flow = flow;
  if (flow.handoff_token) {
    const { session } = await call(visitor, "POST", `${project}/sessions/exchange`, {
      handoff_token: flow.handoff_token,
    });
    if (mistake === "disowns") {
      visitor.flow = { ...before, step: { ...before.step, error: "Your account is disabled." } };
      return "/step";
    }
    const user = await call(visitor, "GET", `${project}/users/${session.user_id}`);
    if (mistake !== "forgets") {
      visitor.email = user.attributes.email;
    }
    return "/";
  }
  if (flow.step.error && mistake === "crashes") {
    throw new Error(`unhandled: ${flow.step.error}`);
  }
  const last = flow.step.actions.some(({ kind }) => kind === "passkey_register");
  if (mistake === "early" && last) {
    visitor.email = visitor.typed;
  }
  return flow.step.redirect_url ?? "/step";
}

async function submit(visitor, action, more = {}) {
  // What signs somebody up: the form, or the passkey they made.
  const makes = action === "submit" || more.challenge_response !== undefined;
  const proofs = makes && visitor.flow.step.gates?.signup_pow ? await solve(visitor) : {};
  return goOn(
    visitor,
    await call(visitor, "POST", `${project}/flows/${visitor.flow.id}/submit`, {
      action,
      // For a provider, also when a new passkey needs a fresh sign-in there.
      return_target: `${origin}/step`,
      ...proofs,
      ...more,
    }),
  );
}

/** The sign-up challenge, which the app's server solves for its visitors. */
async function solve(visitor) {
  const { step } = await call(visitor, "GET", `${project}/flows/${visitor.flow.id}`);
  const { protocol, challenge_id, nonce, salt, key_prefix } = step.gates.signup_pow.challenge;
  const input = Buffer.concat([Buffer.from(nonce, "hex"), Buffer.alloc(4)]);
  for (let n = 0; n < 512; n += 1) {
    input.writeUInt32BE(n, 16);
    const key = pbkdf2Sync(input, Buffer.from(salt, "hex"), 5000, 32, "sha256").toString("hex");
    if (key.startsWith(key_prefix)) {
      const signup_pow = JSON.stringify({ protocol, challenge_id, derived_key: key });
      return { gate_proofs: { signup_pow } };
    }
  }
  throw new Error("the sign-up challenge has no solution");
}

const HEADER = `<header><h2>The shop</h2><form action="/search">
  <input type="search" name="q" aria-label="Search"><button>Search</button>
</form></header>`;
const FOOTER = `<footer><form action="/newsletter">
  <label>Our newsletter <input type="email" name="newsletter"></label><button>Sign up</button>
</form></footer>`;

const plain = (name) => name.split("#").at(-1);

/** Text as a page shows it, whatever somebody typed or Zitadel answered. */
const html = (text) =>
  String(text).replace(/[&<>"']/g, (character) => `&#${character.charCodeAt(0)};`);

function stepPage({ step }) {
  const inputs = step.fields.map((field) => {
    const name = plain(field.name);
    const label = html(LABELS[name] ?? name.replaceAll("_", " "));
    const value = typeof field.value === "string" ? ` value="${html(field.value)}"` : "";
    return field.type === "checkbox"
      ? `<label><input type="checkbox" name="${html(name)}" required> I accept the ${label}</label>`
      : `<label>${label} <input type="${html(field.type)}" name="${html(name)}" autocomplete="${html(field.autocomplete ?? "")}"${value} required></label>`;
  });
  const button = ({ name, kind }) =>
    kind === "navigate" && !WORDS[name]
      ? `<a href="/${name === "register" ? "sign-up" : "sign-in"}">${name === "register" ? "Create an account" : "I have an account"}</a>`
      : `<button name="action" value="${html(name)}"${kind === "submit" ? " disabled" : " formnovalidate"}>${html(WORDS[name] ?? name)}</button>`;
  const bait = `<input name="website" tabindex="-1" autocomplete="off" style="position: absolute; left: -9999px">`;
  const show = step.fields.some(({ type }) => type === "password")
    ? `<button type="button" onclick="this.form.password.type = 'text'">Show password</button>`
    : "";
  const refusal = step.error && mistake !== "silent";
  return `
    <h1>${TITLES[step.purpose] ?? "Almost there"}</h1>
    ${refusal ? `<p class="refusal">${html(REFUSALS[step.error] ?? step.error)}</p>` : ""}
    <form method="post" action="/step">${bait}${inputs.join("")}${show}${step.actions.map(button).join("")}</form>
    <script>setTimeout(() => document.querySelector("main button:disabled")?.removeAttribute("disabled"), 400)</script>
    <div><template shadowrootmode="open">${(step.sso_providers ?? [])
      .map(
        ({ id, name }) =>
          `<form method="post" action="/provider"><button name="id" value="${html(id)}">Continue with ${html(name)}</button></form>`,
      )
      .join("")}</template></div>
    ${step.challenge ? ceremony(step.challenge) : ""}`;
}

/** Ask the browser for a passkey, and send what it gives. */
const ceremony = ({ method, options }) => `<script type="module">
  const options = ${JSON.stringify(options.publicKey ?? options).replaceAll("<", "\\u003c")};
  const credential = ${
    method === "passkey_register"
      ? "await navigator.credentials.create({ publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(options) })"
      : "await navigator.credentials.get({ publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(options) })"
  };
  const { next } = await (await fetch("/passkey", { method: "POST", body: JSON.stringify(credential) })).json();
  location.href = next;
</script>`;

const home = ({ email }) =>
  `<h1>The shop</h1><p>${email ? "Welcome back." : "Nobody is signed in."}</p><a href="/sign-in">Sign in</a>`;

async function answer(request, visitor) {
  const { pathname: path, search } = new URL(request.url, origin);
  const chunks = await Array.fromAsync(request);
  const body = Buffer.concat(chunks).toString();
  const form = Object.fromEntries(new URLSearchParams(body));
  switch (`${request.method} ${path}`) {
    case "GET /":
      return { page: home(visitor) };
    case "GET /account":
      return { page: `<h1>Your account</h1><p>${html(visitor.email ?? "Sign in to see it.")}</p>` };
    case "GET /sign-in":
    case "GET /sign-up": {
      if (path === "/sign-up" && NO_SIGN_UP[mistake]) {
        return NO_SIGN_UP[mistake];
      }
      visitor.cookies.clear();
      const purpose = path === "/sign-up" ? "register" : "login";
      const flow = await call(visitor, "POST", `${project}/flows`, { purpose }).catch((error) => {
        // Zitadel knows no way to sign up here.
        if (error.status === 404 && purpose === "register") return undefined;
        throw error;
      });
      return flow
        ? { to: await goOn(visitor, flow) }
        : { page: "<h1>Sign-up is closed</h1><p>We take no new accounts right now.</p>" };
    }
    case "GET /step":
      return { page: stepPage(visitor.flow) };
    case "POST /step": {
      const { action, website, ...values } = form;
      if (website) {
        return { status: 400, page: "<h1>No robots, please</h1>" };
      }
      visitor.typed = values.email ?? visitor.typed;
      const { step } = visitor.flow;
      if (NO_FURTHER[mistake] && step.purpose === "register" && action === "submit") {
        step.error = NO_FURTHER[mistake];
        return { to: "/step" };
      }
      if (mistake === "trusts") {
        visitor.email = visitor.typed;
        return { to: "/" };
      }
      const fields = Object.fromEntries(
        visitor.flow.step.fields.map(({ name, type }) => [
          name,
          type === "checkbox" ? values[plain(name)] === "on" : values[plain(name)],
        ]),
      );
      return { to: await submit(visitor, action, { fields }) };
    }
    case "POST /provider":
      return { to: await submit(visitor, "sso", { sso_provider_id: form.id }) };
    case "POST /passkey": {
      const { challenge_id, method } = visitor.flow.step.challenge;
      const challenge_response = { challenge_id, method, proof: JSON.parse(body) };
      return { json: { next: await submit(visitor, method, { challenge_response }) } };
    }
    default: {
      const [, slug] = /^\/__nextgen\/idp\/([^/]+)\/callback$/.exec(path) ?? [];
      if (!slug) {
        return { status: 404, page: "<h1>Not found</h1>" };
      }
      await call(visitor, "GET", `${ZITADEL_URL}/idp/${slug}/callback${search}`);
      const flow = await call(visitor, "GET", `${project}/flows/${visitor.flow.id}`);
      return { to: await goOn(visitor, flow) };
    }
  }
}

createServer(async (request, response) => {
  const [, known] = /visitor=([\w-]+)/.exec(request.headers.cookie ?? "") ?? [];
  const id = visitors.has(known) ? known : randomUUID();
  const visitor = visitors.get(id) ?? { cookies: new Map() };
  visitors.set(id, visitor);
  const headers = { "set-cookie": `visitor=${id}; Path=/; HttpOnly; SameSite=Lax` };
  try {
    const { to, page, json, status = 200 } = await answer(request, visitor);
    if (to) {
      response.writeHead(303, { ...headers, location: to }).end();
    } else if (json) {
      response.writeHead(200, { ...headers, "content-type": "application/json" });
      response.end(JSON.stringify(json));
    } else {
      response.writeHead(status, { ...headers, "content-type": "text/html; charset=utf-8" });
      response.end(`<!doctype html><title>The shop</title>${HEADER}<main>${page}</main>${FOOTER}`);
    }
  } catch (error) {
    console.error(error.message);
    response.writeHead(500, { "content-type": "text/html" });
    response.end("<h1>Something broke</h1>");
  }
}).listen(PORT, () => console.log(`the shop is open on ${origin}`));
