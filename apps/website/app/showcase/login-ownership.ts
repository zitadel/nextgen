// Embedded login's picture (login-ownership-frame.tsx): one login, four ways
// to own more of it. Its Words tab works out the login's text by the
// lookup the docs state (apps/docs/content/docs/guides/customize-copy.mdx,
// Choose the language) over the dictionaries the component ships
// (packages/components/src/orchestrator/locales: en.ts, de.ts, it.ts), word
// for word for the keys the flows below show. Its Flow and Eject tabs show
// only what the recorded run deployed (showcase/runs.ts). The spec checks
// the lookup against the docs' examples.

import type { Screen } from "./types";

/** A language the login ships a dictionary for. */
export type Lang = "en" | "de" | "it";
export const LANGS: readonly { lang: Lang; name: string }[] = [
  { lang: "en", name: "English" },
  { lang: "de", name: "German" },
  { lang: "it", name: "Italian" },
];

type Key =
  | "identifier.title"
  | "identifier.description"
  | "identifier.field.email"
  | "identifier.field.email.placeholder"
  | "identifier.field.password"
  | "identifier.action.continue"
  | "identifier.action.passkey"
  | "identifier.action.register.lead"
  | "identifier.action.register.link"
  | "password.title"
  | "password.description"
  | "password.field.password"
  | "password.action.signin"
  | "password.action.passkey"
  | "passkey-first.title"
  | "passkey-first.description"
  | "passkey-first.action.passkey"
  | "passkey-first.action.email_fallback"
  | "done.title"
  | "signed-in.logout";

// The shipped dictionaries' entries for those keys, word for word.
const BUILT_IN: Record<Lang, Record<Key, string>> = {
  en: {
    "identifier.title": "Sign in",
    "identifier.description": "Enter your email to continue",
    "identifier.field.email": "Email",
    "identifier.field.email.placeholder": "you@example.com",
    "identifier.field.password": "Password",
    "identifier.action.continue": "Continue",
    "identifier.action.passkey": "Sign in with a passkey",
    "identifier.action.register.lead": "Don't have an account? ",
    "identifier.action.register.link": "Sign up",
    "password.title": "Sign in",
    "password.description": "Enter your password",
    "password.field.password": "Password",
    "password.action.signin": "Sign in",
    "password.action.passkey": "Sign in with a passkey",
    "passkey-first.title": "Sign in",
    "passkey-first.description": "Use your passkey to continue",
    "passkey-first.action.passkey": "Continue with passkey",
    "passkey-first.action.email_fallback": "Sign in another way",
    "done.title": "You're signed in",
    "signed-in.logout": "Sign out",
  },
  de: {
    "identifier.title": "Anmelden",
    "identifier.description": "Gib deine E-Mail-Adresse ein, um fortzufahren",
    "identifier.field.email": "E-Mail",
    "identifier.field.email.placeholder": "du@beispiel.de",
    "identifier.field.password": "Passwort",
    "identifier.action.continue": "Weiter",
    "identifier.action.passkey": "Mit Passkey anmelden",
    "identifier.action.register.lead": "Noch kein Konto? ",
    "identifier.action.register.link": "Registrieren",
    "password.title": "Anmelden",
    "password.description": "Gib dein Passwort ein",
    "password.field.password": "Passwort",
    "password.action.signin": "Anmelden",
    "password.action.passkey": "Mit Passkey anmelden",
    "passkey-first.title": "Anmelden",
    "passkey-first.description": "Verwende deinen Passkey, um fortzufahren",
    "passkey-first.action.passkey": "Weiter mit Passkey",
    "passkey-first.action.email_fallback": "Auf andere Weise anmelden",
    "done.title": "Du bist angemeldet",
    "signed-in.logout": "Abmelden",
  },
  it: {
    "identifier.title": "Accedi",
    "identifier.description": "Inserisci la tua e-mail per continuare",
    "identifier.field.email": "E-mail",
    "identifier.field.email.placeholder": "tu@esempio.com",
    "identifier.field.password": "Password",
    "identifier.action.continue": "Continua",
    "identifier.action.passkey": "Accedi con passkey",
    "identifier.action.register.lead": "Non hai un account? ",
    "identifier.action.register.link": "Registrati",
    "password.title": "Accedi",
    "password.description": "Inserisci la tua password",
    "password.field.password": "Password",
    "password.action.signin": "Accedi",
    "password.action.passkey": "Accedi con passkey",
    "passkey-first.title": "Accedi",
    "passkey-first.description": "Usa la tua passkey per continuare",
    "passkey-first.action.passkey": "Continua con passkey",
    "passkey-first.action.email_fallback": "Accedi in un altro modo",
    "done.title": "Sei connesso",
    "signed-in.logout": "Esci",
  },
};

/** The `locales` a page passes: per language, keys and their new text. */
export type Locales = Partial<Record<Lang, Partial<Record<string, string>>>>;

/**
 * A key's text for a visitor in `lang`, the first that has one of: your
 * entries for their language; the built-in texts for it; your `en` entries;
 * the built-in English (customize-copy.mdx, Choose the language).
 */
export function text(key: Key, lang: Lang, locales: Locales = {}): string {
  return (
    locales[lang]?.[key] ?? BUILT_IN[lang][key] ?? locales.en?.[key] ?? BUILT_IN.en[key] ?? key
  );
}

/** The flows the recorded run deployed, by the step their sign-in starts on. */
export type FlowChoice = "password-first" | "passkey-first" | "one-screen";
export const FLOWS: readonly { flow: FlowChoice; name: string }[] = [
  { flow: "password-first", name: "Password first" },
  { flow: "passkey-first", name: "Passkey first" },
  { flow: "one-screen", name: "One screen" },
];

/**
 * The sign-in's screens for `flow`, each as the default template draws its
 * step in `lang` with `locales`: setup's identifier → password → done; the
 * passkey-first preset's passkey step, whose "Sign in another way" leads to
 * the identifier and password steps, each with a passkey button too; and
 * the docs' identifier step asking for the email and the password at once.
 */
export function signInScreens(flow: FlowChoice, lang: Lang, locales: Locales = {}): Screen[] {
  const t = (key: Key) => text(key, lang, locales);
  const nav = {
    lead: t("identifier.action.register.lead"),
    link: t("identifier.action.register.link"),
  };
  const email = {
    label: t("identifier.field.email"),
    type: "email" as const,
    placeholder: t("identifier.field.email.placeholder"),
    required: true,
  };
  const done: Screen = { title: t("done.title"), fields: [], action: t("signed-in.logout") };
  const identifier: Screen = {
    title: t("identifier.title"),
    subtitle: t("identifier.description"),
    fields: [email],
    action: t("identifier.action.continue"),
    nav,
  };
  const password: Screen = {
    title: t("password.title"),
    subtitle: t("password.description"),
    fields: [{ label: t("password.field.password"), type: "password", required: true }],
    action: t("password.action.signin"),
    nav,
  };
  if (flow === "one-screen") {
    return [
      {
        ...identifier,
        fields: [
          email,
          { label: t("identifier.field.password"), type: "password", required: true },
        ],
      },
      done,
    ];
  }
  if (flow === "passkey-first") {
    return [
      {
        title: t("passkey-first.title"),
        subtitle: t("passkey-first.description"),
        fields: [],
        action: t("passkey-first.action.passkey"),
        secondary: t("passkey-first.action.email_fallback"),
        nav,
        advanceOn: "secondary",
      },
      { ...identifier, secondary: t("identifier.action.passkey") },
      { ...password, secondary: t("password.action.passkey") },
      done,
    ];
  }
  return [identifier, password, done];
}

/** One event of the recorded sign-in, as `event list` printed it, and what it means. */
export type ServerEvent = { type: string; check?: string; caption: string };

/**
 * What the server did for Robin's recorded sign-in through setup's flow, in
 * the order `event list --filter correlation_id=… --sort occurred_at:asc`
 * printed its events (its `request.api` rows left out), each with the
 * screen it follows: the login opening, the email's step, the password's.
 */
export const SIGN_IN_EVENTS: readonly (ServerEvent & { after: number })[] = [
  { type: "auth.attempt.created", caption: "The sign-in started.", after: 0 },
  { type: "auth.check.succeeded", check: "User", caption: "The account was found.", after: 1 },
  { type: "auth.check.succeeded", check: "Password", caption: "The password matched.", after: 2 },
  { type: "auth.attempt.handed_off", caption: "Your app took over.", after: 2 },
  { type: "session.established", caption: "A session began.", after: 2 },
  { type: "auth.token.issued", caption: "Your app got its token.", after: 2 },
];

/** What Robin's recorded sign-up added to those: its proof of work, issued and spent. */
export const SIGN_UP_EVENTS: readonly ServerEvent[] = [
  { type: "flow.signup_challenge.issued", caption: "A proof of work to solve." },
  { type: "flow.signup_challenge.consumed", caption: "Solved, and spent." },
];

/** How many of SIGN_IN_EVENTS have happened once the visitor reached `screen` of setup's flow. */
export function eventsBy(screen: number): number {
  return SIGN_IN_EVENTS.filter((event) => event.after <= screen).length;
}

/** A line of a diff to draw, or the break between two hunks. */
export type DrawnLine = { kind: "context" | "added" | "removed" | "gap"; text: string };

/** A `git diff`'s lines without its headers, a break where a hunk starts after the first. */
export function diffLines(diff: string): DrawnLine[] {
  const lines: DrawnLine[] = [];
  let hunks = 0;
  for (const line of diff.split("\n")) {
    if (/^(diff --git |index |--- |\+\+\+ )/.test(line)) continue;
    if (line.startsWith("@@")) {
      if (hunks++ > 0) lines.push({ kind: "gap", text: "" });
      continue;
    }
    const kind = line.startsWith("+") ? "added" : line.startsWith("-") ? "removed" : "context";
    lines.push({ kind, text: line.slice(1) });
  }
  return lines;
}

/** Where the login's template comes from: the built-in one, or a design ejected into the repo. */
export type Template = "built-in" | "centered" | "minimal";
export const TEMPLATES: readonly { template: Template; name: string }[] = [
  { template: "built-in", name: "Built-in" },
  { template: "centered", name: "centered" },
  { template: "minimal", name: "minimal" },
];

/**
 * Each ejected design as the recorded run ejected and deployed it: the
 * command and its lines, the branding.json it left (the centered one with
 * a made-up mark the app serves on localhost as its `logo_url`), and the
 * deploy's last line.
 */
export const EJECTS: Record<
  Exclude<Template, "built-in">,
  { command: string; output: readonly string[]; branding: string; release: string }
> = {
  centered: {
    command: "npx @zitadel/cli@latest branding eject --non-interactive",
    output: [
      "Wrote .zitadel/branding/branding.json",
      "Wrote .zitadel/branding/login.liquid",
      "Wrote .zitadel/branding/README.md",
      "Ejected the centered design into .zitadel/branding/",
    ],
    branding: `{
  "$schema": "../meta/branding.json",
  "layout": "centered",
  "liquid_template": {
    "$file": "./login.liquid"
  },
  "logo_url": "http://localhost:3000/mark.svg"
}`,
    release: "Release sha256:c698e84ca740 is now live on http://localhost:3000.",
  },
  minimal: {
    command: "npx @zitadel/cli@latest branding eject --design minimal --force --non-interactive",
    output: [
      "Files: 2 written, 2 unchanged",
      "Wrote .zitadel/branding/branding.json",
      "Wrote .zitadel/branding/login.liquid",
      "Ejected the minimal design into .zitadel/branding/",
    ],
    branding: `{
  "$schema": "../meta/branding.json",
  "layout": "centered",
  "liquid_template": {
    "$file": "./login.liquid"
  }
}`,
    release: "Release sha256:ee0ea8fddafd is now live on http://localhost:3000.",
  },
};

/** The component in the page setup wrote (app/login/page.tsx), with `locales` added. */
export function loginPageLines(locales: Locales): DrawnLine[] {
  const value = Object.entries(locales)
    .map(
      ([lang, keys]) =>
        `${lang}: { ${Object.entries(keys ?? {})
          .map(([key, value]) => `${JSON.stringify(key)}: ${JSON.stringify(value)}`)
          .join(", ")} }`,
    )
    .join(", ");
  return [
    { kind: "context", text: "<Login" },
    { kind: "context", text: '  variant="page"' },
    { kind: "context", text: "  project={project}" },
    { kind: "context", text: '  purpose="login"' },
    { kind: "context", text: '  postSignInUrl="/profile"' },
    { kind: "added", text: `  locales={{ ${value} }}` },
    { kind: "context", text: "/>" },
  ];
}
