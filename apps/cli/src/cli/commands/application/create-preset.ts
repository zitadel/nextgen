import { readFile } from "node:fs/promises";
import { join } from "node:path";

import { webApplication } from "@zitadel/config/application-presets";

import type { SuggestedCommand } from "@/lib/suggestion";
import type { Questions } from "@/lib/ui";

/** Client kinds a person may pick on the wire (`--preset`). */
export const PRESET_IDS = ["web", "spa", "native"] as const;

export type Preset = (typeof PRESET_IDS)[number];

/** Kind-menu choice that opens the Help me choose wizard; never a `--preset`. */
export const HELP = "help" as const;

export type KindChoice = Preset | typeof HELP;

/** Presets that are listed but not yet creatable. */
export const COMING_SOON_PRESETS = ["spa", "native"] as const satisfies readonly Preset[];

/** What {@link ApplicationCreate} settles before a dry run or a write. */
export type Intended = Readonly<{
  name: string;
  slug: string;
  preset: Preset;
  redirectUris: readonly [string, ...string[]];
  origins: readonly string[];
  /** Project variable the confidential web client's secret references. */
  secretVariable: string;
  /** Opaque OAuth client_id written into the declared document. */
  clientId: string;
}>;

/** One preset's labels and redirect suggestions. */
export type PresetProfile = Readonly<{
  id: Preset;
  label: string;
  hint: string;
  redirectSuggestions: readonly [string, ...string[]];
  clientType: "confidential" | "public";
  wantsOrigins: boolean;
  /** When true, the kind menu lists it disabled and `--preset` refuses. */
  comingSoon: boolean;
}>;

/** Profiles for every `--preset` value. */
export const PRESET_PROFILES: Readonly<Record<Preset, PresetProfile>> = {
  web: {
    id: "web",
    label: "Website with a backend",
    hint: "Your server handles sign-in and can keep a secret, e.g. Next.js, Rails, Django.",
    redirectSuggestions: [
      "http://localhost:3000/auth/callback",
      "http://localhost:3000/api/auth/callback/zitadel",
    ],
    clientType: "confidential",
    wantsOrigins: false,
    comingSoon: false,
  },
  spa: {
    id: "spa",
    label: "Browser-only app",
    hint: "Coming soon",
    redirectSuggestions: ["http://localhost:5173/callback"],
    clientType: "public",
    wantsOrigins: true,
    comingSoon: true,
  },
  native: {
    id: "native",
    label: "Mobile or desktop app",
    hint: "Coming soon",
    redirectSuggestions: ["com.acme.tunes:/callback", "http://127.0.0.1/callback"],
    clientType: "public",
    wantsOrigins: false,
    comingSoon: true,
  },
};

/**
 * The project variable name for a web client's secret from the application slug.
 *
 * @param slug - The application slug (`acme-dashboard`).
 * @returns Upper-snake name (`ACME_DASHBOARD_WEB_CLIENT_SECRET`).
 */
export function secretVariableFromSlug(slug: string): string {
  return `${slug.replaceAll("-", "_").toUpperCase()}_WEB_CLIENT_SECRET`;
}

/**
 * A lightweight sniff of `package.json` for a preset highlight. Never skips
 * the kind question; never selects Help me choose. Coming-soon presets fall
 * back to `web` so a disabled option is never the initial value.
 *
 * @param cwd - The project directory.
 * @returns The suggested preset, or `web` when nothing matches.
 */
export async function sniffPreset(cwd: string): Promise<Preset> {
  try {
    const raw = await readFile(join(cwd, "package.json"), "utf8");
    const pkg = JSON.parse(raw) as {
      dependencies?: Record<string, string>;
      devDependencies?: Record<string, string>;
      scripts?: Record<string, string>;
    };
    const names = new Set([
      ...Object.keys(pkg.dependencies ?? {}),
      ...Object.keys(pkg.devDependencies ?? {}),
    ]);
    const scripts = Object.values(pkg.scripts ?? {}).join(" ");
    if (
      names.has("next") ||
      names.has("nuxt") ||
      names.has("@remix-run/react") ||
      names.has("@remix-run/node") ||
      /\brails\b/.test(scripts)
    ) {
      return "web";
    }
    if (
      names.has("electron") ||
      names.has("@tauri-apps/api") ||
      names.has("react-native") ||
      names.has("expo") ||
      names.has("vite") ||
      names.has("react") ||
      names.has("vue") ||
      names.has("@angular/core")
    ) {
      // spa/native are Coming soon — highlight web instead of a disabled option.
      return "web";
    }
  } catch {
    // No package.json or unreadable — keep the default highlight.
  }
  return "web";
}

/** Dependencies for asking which preset to use. */
export type AskPresetDeps = Readonly<{
  ask: Questions;
  say: (text: string) => void;
  cwd: string;
  retry: SuggestedCommand;
}>;

/**
 * Asks which client kind to create, including Help me choose. Spa and native
 * are listed as Coming soon (disabled).
 *
 * @param deps - Asker, cwd for sniff, and the retry suggestion.
 * @returns The resolved preset (never `help`; never a Coming-soon preset).
 */
export async function askPreset(deps: AskPresetDeps): Promise<Preset> {
  const sniffed = await sniffPreset(deps.cwd);
  const choice = await deps.ask.select({
    name: "preset",
    message: "What are you connecting first?",
    flag: "--preset",
    retry: deps.retry,
    initialValue: sniffed,
    options: [
      ...PRESET_IDS.map((value) => {
        const profile = PRESET_PROFILES[value];
        return {
          value: value as KindChoice,
          label: profile.label,
          hint: profile.hint,
          ...(profile.comingSoon ? { disabled: true as const } : {}),
        };
      }),
      {
        value: HELP,
        label: "Help me choose",
        hint: "Answer two quick questions",
      },
    ],
  });
  if (choice !== HELP) {
    return choice;
  }
  const preset = await helpMeChoose(deps);
  deps.say(`Using preset: ${PRESET_PROFILES[preset].label} (--preset ${preset})`);
  return preset;
}

/**
 * Taxonomy B: browser vs installed, then whether a server keeps a secret.
 * Paths that would map to spa or native throw so the caller can refuse
 * Coming soon (the kind menu already disables those options).
 *
 * @param deps - Asker and say.
 * @returns `web` when the answers map to a website with a backend.
 * @throws When the answers would pick spa or native.
 */
export async function helpMeChoose(deps: Pick<AskPresetDeps, "ask" | "say">): Promise<Preset> {
  const where = await deps.ask.select({
    name: "sign-in surface",
    message: "Does sign-in run in a browser, or as an installed app?",
    options: [
      {
        value: "browser" as const,
        label: "Browser",
        hint: "Users open it at a web address",
      },
      {
        value: "installed" as const,
        label: "Installed app",
        hint: "Users download and install it",
      },
    ],
  });
  if (where === "installed") {
    return "native";
  }
  deps.say(
    "The sign-in callback is the URL users return to after signing in. Choose Yes if server code receives it, e.g. a Next.js route handler or Express route. Choose No if browser code receives it, even if you also have a separate API.",
  );
  const keepsSecret = await deps.ask.select({
    name: "client secret",
    message: "Does your server keep a client secret?",
    options: [
      {
        value: "yes" as const,
        label: "Yes",
        hint: "Server code receives the callback and stores a secret",
      },
      {
        value: "no" as const,
        label: "No",
        hint: "Browser code receives it",
      },
    ],
  });
  return keepsSecret === "yes" ? "web" : "spa";
}

/**
 * The declared application body for a dry run (web confidential, without
 * client_id / secret — those are minted only on a real write).
 *
 * @param intended - The settled inputs.
 * @returns The application document shape a release declares.
 */
export function declaredPreviewBody(intended: Intended): ReturnType<typeof webApplication> {
  return webApplication({
    slug: intended.slug,
    name: intended.name,
    redirectUris: [...intended.redirectUris] as [string, ...string[]],
  });
}

/**
 * How the client type is named on the success summary.
 *
 * @param clientType - confidential or public.
 * @returns The parenthetical label.
 */
export function clientKindLabel(clientType: "confidential" | "public"): string {
  return clientType === "confidential" ? "(confidential)" : "(public · PKCE · no secret)";
}
