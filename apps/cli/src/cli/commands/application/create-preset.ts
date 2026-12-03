import { webApplication } from "@zitadel/config/application-presets";

import { type Refusal, refusalError } from "@/cli/core/refusal";
import type { SuggestedCommand } from "@/lib/suggestion";
import type { Questions } from "@/lib/ui";

/** Client kinds a person may pick on the wire (`--preset`). */
export const PRESET_IDS = ["web", "spa", "native"] as const;

export type Preset = (typeof PRESET_IDS)[number];

/** Kind-menu choice that opens the Help me choose wizard; never a `--preset`. */
const HELP = "help" as const;

type KindChoice = Preset | typeof HELP;

/** How spa/native are refused until unlocked. */
const COMING_SOON_PRESET_REFUSAL = {
  message:
    "--preset {preset} is coming soon. Use --preset web for a website with a backend (confidential client, secret + PKCE)",
  hint: "Pass --preset web, or run without --non-interactive and pick Website with a backend.",
} as const satisfies Refusal;

/**
 * What {@link ApplicationCreate} settles before a dry run or a write. Web only
 * while spa/native are Coming soon; `client_id` is minted only on apply.
 */
export type Intended = Readonly<{
  name: string;
  slug: string;
  preset: "web";
  redirectUris: readonly [string, ...string[]];
  /** Project variable the confidential web client's secret references. */
  secretVariable: string;
}>;

/** One preset's labels and redirect suggestions. */
export type PresetProfile = Readonly<{
  id: Preset;
  label: string;
  hint: string;
  redirectSuggestions: readonly [string, ...string[]];
  /** Placeholder for Custom…; may be a native private-use example that is not pickable. */
  customPlaceholder: string;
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
    customPlaceholder: "http://localhost:3000/auth/callback",
    comingSoon: false,
  },
  spa: {
    id: "spa",
    label: "Browser-only app",
    hint: "Coming soon",
    redirectSuggestions: ["http://localhost:5173/callback"],
    customPlaceholder: "http://localhost:5173/callback",
    comingSoon: true,
  },
  native: {
    id: "native",
    label: "Mobile or desktop app",
    hint: "Coming soon",
    // Private-use `com.acme.tunes:/callback` stays Custom… placeholder only.
    redirectSuggestions: ["http://127.0.0.1/callback"],
    customPlaceholder: "com.acme.tunes:/callback",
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

/** Dependencies for asking which preset to use. */
export type AskPresetDeps = Readonly<{
  ask: Questions;
  say: (text: string) => void;
  retry: SuggestedCommand;
}>;

/**
 * Asks which client kind to create, including Help me choose. Spa and native
 * are listed as Coming soon (disabled). Always highlights web.
 *
 * @param deps - Asker and the retry suggestion.
 * @returns `web` (Help me choose refuses spa/native in place).
 */
export async function askPreset(deps: AskPresetDeps): Promise<"web"> {
  const choice = await deps.ask.select({
    name: "preset",
    message: "What are you connecting first?",
    flag: "--preset",
    retry: deps.retry,
    initialValue: "web",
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
    refuseComingSoon(choice as Preset);
    return "web";
  }
  const preset = await helpMeChoose(deps);
  deps.say(`Using preset: ${PRESET_PROFILES[preset].label} (--preset ${preset})`);
  return preset;
}

/**
 * Refuses spa/native until those presets are unlocked.
 *
 * @param preset - The settled or chosen preset.
 */
export function refuseComingSoon(preset: Preset): void {
  if (PRESET_PROFILES[preset].comingSoon) {
    throw refusalError(COMING_SOON_PRESET_REFUSAL, { preset });
  }
}

/**
 * Taxonomy B: browser vs installed, then whether a server keeps a secret.
 * Paths that map to spa or native refuse Coming soon in place — never return
 * a Coming-soon preset for the caller to announce then refuse.
 *
 * @param deps - Asker and say.
 * @returns `web` when the answers map to a website with a backend.
 */
async function helpMeChoose(deps: Pick<AskPresetDeps, "ask" | "say">): Promise<"web"> {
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
    refuseComingSoon("native");
  }
  const keepsSecret = await deps.ask.select({
    name: "client secret",
    message:
      "Does your server keep a client secret? Choose Yes if server code receives the sign-in callback (for example a Next.js route handler or Express route). Choose No if browser code receives it, even if you also have a separate API.",
    options: [
      {
        value: "yes" as const,
        label: "Yes",
        hint: "Server code receives the callback and stores a secret",
      },
      {
        value: "no" as const,
        label: "No",
        hint: "Browser code receives the callback",
      },
    ],
  });
  if (keepsSecret === "no") {
    refuseComingSoon("spa");
  }
  return "web";
}

/** Editor `$schema` pointer for a declared application file. */
const APPLICATION_SCHEMA_REF = "../meta/application.json";

/** One confidential web client on a declared application document. */
type DeclaredWebClient = ReturnType<typeof webApplication>["clients"][number] & {
  client_id?: string;
  secret?: string;
};

/** Declared application body for preview (no id/secret) or apply (both set). */
export type DeclaredApplicationBody = Omit<ReturnType<typeof webApplication>, "clients"> & {
  $schema: string;
  clients: [DeclaredWebClient, ...DeclaredWebClient[]];
};

/**
 * The declared application document for preview or apply. Preview omits
 * `client_id` and `secret` (minted only on a real write); apply passes both.
 *
 * @param intended - The settled inputs.
 * @param write - Opaque client id and secret variable for a real write.
 * @returns The application document shape a release declares.
 */
export function declaredApplicationBody(
  intended: Intended,
  write?: { clientId: string; secretVariable: string },
): DeclaredApplicationBody {
  const base = webApplication({
    slug: intended.slug,
    name: intended.name,
    redirectUris: [...intended.redirectUris] as [string, ...string[]],
  });
  const [presetClient] = base.clients;
  if (presetClient === undefined) {
    throw new Error("webApplication must return one client");
  }
  const client: DeclaredWebClient =
    write === undefined
      ? presetClient
      : {
          ...presetClient,
          client_id: write.clientId,
          secret: `\${{ ${write.secretVariable} }}`,
        };
  return {
    $schema: APPLICATION_SCHEMA_REF,
    ...base,
    clients: [client],
  };
}

/**
 * How the confidential client type is named on the success summary.
 *
 * @returns The parenthetical label.
 */
export function clientKindLabel(): string {
  return "(confidential)";
}
