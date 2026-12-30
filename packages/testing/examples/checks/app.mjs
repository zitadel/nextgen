/**
 * An app that draws its own login, for the checks to walk in a browser. Its
 * server makes the sign-in calls and draws what an answer lists as plain pages,
 * with words of its own: no component and no SDK, as an app somebody wrote for
 * themselves. Its pages hold what real ones do beside the login: a search, a
 * newsletter, a bait for bots, and a button that takes a moment before it can
 * be pressed.
 *
 * Its argument leaves in a mistake such an app can have, for the tests to find:
 *
 * - `forgets`: does not keep the session it gets;
 * - `trusts`: takes people for who they say they are, before any proof;
 * - `early`: lets people in after the password, without the second factor;
 * - `silent`: has no page to create a passkey on, and says nothing to who needs one;
 * - `crashes`: the same, and answers with an error page;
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

/** What the app knows about each browser, by its cookie. */
const visitors = new Map();

/** What its pages can show. Zitadel offers nothing else. */
const CAN = ["password", "passkey", "redirect", "collect"];
if (mistake !== "silent" && mistake !== "crashes") {
  CAN.push("passkey_register");
}

const LABELS = { email: "Email", password: "Password", given_name: "First name" };
const WORDS = {
  password: "Continue",
  collect: "Continue",
  passkey: "Use your passkey",
  passkey_register: "Create a passkey",
};
const REFUSALS = {
  "sign_in.refused": "That email or password is not right.",
  "sign_in.action_not_supported": "You need a second way to prove it is you.",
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

/** Call Zitadel as the app's server. */
async function call(path, body) {
  const response = await fetch(`${ZITADEL_URL}/api/v1/projects/${ZITADEL_PROJECT_ID}${path}`, {
    method: body ? "POST" : "GET",
    headers: {
      "content-type": "application/json",
      authorization: `Bearer ${ZITADEL_PROJECT_SECRET}`,
    },
    body: body && JSON.stringify({ origin, ...body }),
  });
  const answer = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw Object.assign(new Error(`${path}: ${answer.message}`), { code: answer.code });
  }
  return answer;
}

const verify = ({ page }, step) => call(`/sign_ins/${page.answer.attempt_id}/verify`, step);

const beginSignUp = async () => ({
  title: "Create your account",
  signsUp: true,
  answer: await call("/sign_ups", { can: CAN }),
});

/** Say something on the page the visitor is on. */
function say(visitor, error) {
  visitor.page = { ...visitor.page, ceremony: undefined, error };
  return "/step";
}

/**
 * Take a sign-in further, and the visitor to whatever Zitadel says is next.
 *
 * @param proof - What they prove themselves with. When it is a new passkey, the
 *   answer to who they are brings what their browser needs for it.
 */
async function goOn(visitor, step, proof) {
  let answer;
  try {
    answer = await step();
  } catch (error) {
    if (!error.code) {
      throw error;
    }
    if (mistake === "crashes") {
      throw new Error(`unhandled: ${error.code}`);
    }
    if (visitor.page.signsUp) {
      // The solved challenge is good for one try.
      visitor.page = await beginSignUp();
    }
    return say(visitor, mistake === "silent" ? undefined : (REFUSALS[error.code] ?? error.code));
  }
  if (answer.state === "done") {
    if (mistake === "disowns") {
      return say(visitor, "Your account is disabled.");
    }
    const user = await call(`/users/${answer.session.user_id}`);
    if (mistake !== "forgets") {
      visitor.email = user.attributes.email;
    }
    return "/";
  }
  if (mistake === "early" && answer.reason === "second_factor") {
    visitor.email = visitor.typed;
  }
  const ceremony = answer.actions.find(({ type, options }) => options && type === proof);
  visitor.page = { title: "Almost there", answer, ceremony };
  return "/step";
}

/** Do what a button of the visitor's page says, with what they typed. */
async function press(visitor, type, values) {
  const { answer, signsUp } = visitor.page;
  const action = answer.actions.find((candidate) => candidate.type === type);
  if (action.options) {
    visitor.page = { ...visitor.page, error: undefined, ceremony: action };
    return "/step";
  }
  const attributes = attributesOf(answer.fields ?? [], values);
  const password = type === "password" ? values.password : undefined;
  if (signsUp) {
    const { attempt_id, captcha } = answer;
    const account = { attempt_id, attributes, password, captcha: solve(captcha) };
    return goOn(visitor, () => call("/sign_ups", account), type);
  }
  const identifier = values[action.identifier?.name];
  return goOn(visitor, () =>
    verify(visitor, type === "collect" ? { attributes } : { identifier, password }),
  );
}

/** What somebody typed, as the attributes of a user: a dot in a name is a level. */
function attributesOf(fields, values) {
  const attributes = {};
  for (const { name, type } of fields) {
    const path = name.split(".");
    const last = path.pop();
    let level = attributes;
    for (const part of path) {
      level[part] ??= {};
      level = level[part];
    }
    const typed = values[name];
    level[last] = type === "checkbox" ? typed === "on" : type === "number" ? Number(typed) : typed;
  }
  return attributes;
}

/** The sign-up challenge, which the app's server solves for its visitors. */
function solve(captcha) {
  if (!captcha) {
    return undefined;
  }
  const { protocol, challenge_id, nonce, salt, key_prefix } = captcha.challenge;
  const input = Buffer.concat([Buffer.from(nonce, "hex"), Buffer.alloc(4)]);
  for (let n = 0; n < 512; n += 1) {
    input.writeUInt32BE(n, 16);
    const key = pbkdf2Sync(input, Buffer.from(salt, "hex"), 5000, 32, "sha256").toString("hex");
    if (key.startsWith(key_prefix)) {
      return JSON.stringify({ protocol, challenge_id, derived_key: key });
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

/** Text as a page shows it, whatever somebody typed or Zitadel answered. */
const html = (text) =>
  String(text).replace(/[&<>"']/g, (character) => `&#${character.charCodeAt(0)};`);

function input({ name, type, autocomplete = "", value = "", read_only }) {
  const label = html(LABELS[name] ?? name.replaceAll(/[._]/g, " "));
  return type === "checkbox"
    ? `<label><input type="checkbox" name="${html(name)}" required> I accept the ${label}</label>`
    : `<label>${label} <input type="${html(type)}" name="${html(name)}" autocomplete="${html(autocomplete)}" value="${html(value)}" required${read_only ? " readonly" : ""}></label>`;
}

function loginPage({ title, answer, signsUp, error, ceremony }) {
  const { actions, fields = [], sign_up_open } = answer;
  const byPassword = actions.find(({ type }) => type === "password");
  const inputs = [...fields];
  if (byPassword) {
    const autocomplete = signsUp ? "new-password" : "current-password";
    inputs.push(...(byPassword.identifier ? [byPassword.identifier] : []));
    inputs.push({ name: "password", type: "password", autocomplete });
  }
  const buttons = actions
    .filter(({ type }) => WORDS[type])
    .map(({ type }) => {
      const sends = type === "password" || type === "collect";
      return `<button name="action" value="${type}" ${sends ? "disabled" : "formnovalidate"}>${WORDS[type]}</button>`;
    });
  const providers = actions
    .filter(({ connection }) => connection)
    .map(
      ({ connection: { slug, name } }) =>
        `<form method="post" action="/provider"><button name="slug" value="${html(slug)}">Continue with ${html(name)}</button></form>`,
    );
  const bait = `<input name="website" tabindex="-1" autocomplete="off" style="position: absolute; left: -9999px">`;
  const show = byPassword
    ? `<button type="button" onclick="this.form.password.type = 'text'">Show password</button>`
    : "";
  return `
    <h1>${title}</h1>
    ${error ? `<p class="refusal">${html(error)}</p>` : ""}
    <form method="post" action="/step">${bait}${inputs.map(input).join("")}${show}${buttons.join("")}</form>
    <script>setTimeout(() => document.querySelector("main button:disabled")?.removeAttribute("disabled"), 400)</script>
    <div><template shadowrootmode="open">${providers.join("")}</template></div>
    ${sign_up_open ? `<a href="/sign-up">Create an account</a>` : ""}
    ${signsUp ? `<a href="/sign-in">I have an account</a>` : ""}
    ${ceremony ? askForPasskey(ceremony) : ""}`;
}

/** Ask the browser for a passkey, and send what it gives. */
const askForPasskey = ({ type, options }) => `<script type="module">
  const options = ${JSON.stringify(options).replaceAll("<", "\\u003c")};
  const credential = ${
    type === "passkey_register"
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
      visitor.page = { title: "Sign in", answer: await call("/sign_ins", { can: CAN }) };
      return { to: "/step" };
    case "GET /sign-up": {
      if (NO_SIGN_UP[mistake]) {
        return NO_SIGN_UP[mistake];
      }
      visitor.page = await beginSignUp().catch((error) => {
        if (error.code === "sign_up.closed") return undefined;
        throw error;
      });
      return visitor.page
        ? { to: "/step" }
        : { page: "<h1>Sign-up is closed</h1><p>We take no new accounts right now.</p>" };
    }
    case "GET /step":
      return { page: loginPage(visitor.page) };
    case "POST /step": {
      const { action, website, ...values } = form;
      if (website) {
        return { status: 400, page: "<h1>No robots, please</h1>" };
      }
      visitor.typed = values.email || visitor.typed;
      if (NO_FURTHER[mistake] && visitor.page.signsUp && action === "password") {
        return { to: say(visitor, NO_FURTHER[mistake]) };
      }
      if (mistake === "trusts") {
        visitor.email = visitor.typed;
        return { to: "/" };
      }
      return { to: await press(visitor, action, values) };
    }
    case "POST /passkey": {
      const passkey = JSON.parse(body);
      return { json: { next: await goOn(visitor, () => verify(visitor, { passkey })) } };
    }
    case "POST /provider": {
      const redirect = { connection: form.slug, return_to: `${origin}/back` };
      const { actions } = await verify(visitor, { redirect });
      const { url, set_cookie } = actions.find((action) => action.url);
      return { to: url, cookie: set_cookie };
    }
    case "GET /back":
      return { to: await goOn(visitor, () => verify(visitor, {})) };
    default: {
      const [, slug] = /^\/__nextgen\/idp\/([^/]+)\/callback$/.exec(path) ?? [];
      if (!slug) {
        return { status: 404, page: "<h1>Not found</h1>" };
      }
      // The provider's answer goes on to Zitadel with the cookie of the browser it came from.
      const provider = `${ZITADEL_URL}/idp/${encodeURIComponent(slug)}`;
      const response = await fetch(`${provider}/callback?${new URLSearchParams(search)}`, {
        redirect: "manual",
        headers: { origin, cookie: request.headers.cookie ?? "" },
      });
      const to = response.headers.get("location");
      return to ? { to } : { status: response.status, page: "<h1>Something went wrong</h1>" };
    }
  }
}

createServer(async (request, response) => {
  const [, known] = /visitor=([\w-]+)/.exec(request.headers.cookie ?? "") ?? [];
  const id = visitors.has(known) ? known : randomUUID();
  const visitor = visitors.get(id) ?? {};
  visitors.set(id, visitor);
  try {
    const { to, page, json, cookie, status = 200 } = await answer(request, visitor);
    const own = `visitor=${id}; Path=/; HttpOnly; SameSite=Lax`;
    const headers = { "set-cookie": cookie ? [own, cookie] : own };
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
