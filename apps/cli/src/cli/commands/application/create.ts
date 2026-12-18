import { randomUUID } from "node:crypto";

import { Flags } from "@oclif/core";
import { webApplication } from "@zitadel/config/application-presets";
import { slugFromDisplayName } from "@zitadel/config/idp";
import { META_SCHEMA_DIR } from "@zitadel/config/meta-schemas";
import { z } from "zod";

import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { EnvironmentCommand } from "@/cli/core/environment-command";
import { dryRunResult } from "@/cli/core/crud/shared";
import { filled, reads, type Refused } from "@/cli/core/flags";
import { refuseOutsideProject } from "@/cli/core/not-a-project";
import { Previewable } from "@/cli/core/previewable";
import { Promptable } from "@/cli/core/promptable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import type { ServerAddresses } from "@/lib/environment";
import { MetaSchemas } from "@/lib/meta-schemas";
import { ZitadelRuntime } from "@/lib/server";
import { isLoopbackHost } from "@/lib/host";
import { WHAT_CHANGED, type SuggestedCommand } from "@/lib/suggestion";
import { escapeControlCharacters } from "@/lib/terminal-text";
import type { Questions } from "@/lib/ui";
import {
  Application,
  CONFIG_DIRECTORIES,
  DiskStore,
  ensureOauthEnabled,
  ZitadelConfig,
} from "@/lib/zitadel";

/** Client kinds a person may pick on the wire (`--preset`). */
const PRESET_IDS = ["web", "spa", "native"] as const;

type Preset = (typeof PRESET_IDS)[number];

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
type Intended = Readonly<{
  name: string;
  slug: string;
  preset: "web";
  redirectUris: readonly [string, ...string[]];
  /** Project variable the confidential web client's secret references. */
  secretVariable: string;
}>;

/** One preset's labels and redirect suggestions. */
type PresetProfile = Readonly<{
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
const PRESET_PROFILES: Readonly<Record<Preset, PresetProfile>> = {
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
function secretVariableFromSlug(slug: string): string {
  return `${slug.replaceAll("-", "_").toUpperCase()}_WEB_CLIENT_SECRET`;
}

/** Dependencies for asking which preset to use. */
type AskPresetDeps = Readonly<{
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
async function askPreset(deps: AskPresetDeps): Promise<"web"> {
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
function refuseComingSoon(preset: Preset): void {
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
type DeclaredApplicationBody = Omit<ReturnType<typeof webApplication>, "clients"> & {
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
function declaredApplicationBody(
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
function clientKindLabel(): string {
  return "(confidential)";
}

/** Sentinel for “Custom…” in a redirect choice list. */
const CUSTOM = "__custom__" as const;

/** How a redirect URI that fails web rules is refused. */
const REDIRECT_URI_INVALID_REFUSAL = {
  message: "{problem}",
  hint: "Fix --redirect-uri and run again.",
} as const satisfies Refusal;

/** How a duplicate redirect URI is refused. */
const REDIRECT_URI_DUPLICATE_REFUSAL = {
  message: "That redirect URI is already listed",
  hint: "Pass each --redirect-uri only once.",
} as const satisfies Refusal;

/** How a missing redirect URI list is refused. */
const REDIRECT_URI_MISSING_REFUSAL = {
  message: "Missing required flag --redirect-uri (repeat for more)",
  hint: "Pass at least one --redirect-uri.",
} as const satisfies Refusal;

/** How a pick that repeats an already-chosen redirect is refused. */
const REDIRECT_URI_ALREADY_CHOSEN_REFUSAL = {
  message: "That redirect URI is already listed",
  hint: "Pick a different callback URL.",
} as const satisfies Refusal;

/** How an invalid interactive redirect pick is refused. */
const REDIRECT_URI_PROMPT_INVALID_REFUSAL = {
  message: "{problem}",
  hint: "Pick a different callback URL.",
} as const satisfies Refusal;

/**
 * Whether a redirect URI is valid for a website callback. Aligns with domain
 * `validateRedirectURI` for https and loopback http (native private-use waits
 * for unlock).
 *
 * @param value - The URI as typed.
 * @returns Why it is refused, or undefined when it is fine.
 */
function redirectUriProblem(value: string): string | undefined {
  const trimmed = value.trim();
  if (trimmed === "") {
    return "Enter a sign-in callback URL";
  }
  if (trimmed.includes("#")) {
    return "A redirect URI may not have a fragment";
  }
  if (!URL.canParse(trimmed)) {
    return "Enter a full URL, starting with the scheme, e.g. https://app.example.com/callback";
  }
  const parsed = new URL(trimmed);
  if (parsed.hash !== "") {
    return "A redirect URI may not have a fragment";
  }
  if (parsed.protocol === "https:") {
    return undefined;
  }
  if (parsed.protocol === "http:" && isLoopbackHost(parsed.hostname)) {
    return undefined;
  }
  return "Sign-in callback must be an https URL, or http on localhost / 127.0.0.0/8";
}

/**
 * Keeps the redirect URI as the person typed it (trim + drop C0 / DEL by
 * code point). The server stores validated strings without WHATWG href
 * rewriting.
 *
 * @param value - A URI that already passed {@link redirectUriProblem}.
 * @returns The cleaned URI.
 */
function normalizeRedirectUri(value: string): string {
  return [...value.trim()]
    .filter((ch) => {
      const code = ch.codePointAt(0) ?? 0;
      return code >= 0x20 && code !== 0x7f;
    })
    .join("");
}

/**
 * Flag-level redirect parse for website callbacks.
 */
const REDIRECT_URI = {
  schema: filled.pipe(
    z.string().refine((value) => {
      return redirectUriProblem(value) === undefined;
    }, "it is not a full URL"),
  ),
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a full URL, starting with the scheme.",
  },
} as const satisfies Refused<string>;

/**
 * Flag-level origin parse (values are refused at settle until spa unlocks).
 */
const ORIGIN = {
  schema: filled,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Origins are coming soon with --preset spa. Drop --origin for --preset web.",
  },
} as const satisfies Refused<string>;

/** Options for {@link askSuggestedValue}. */
type SuggestedValueAsk = Readonly<{
  name: string;
  message: string;
  flag: string;
  suggestions: readonly string[];
  /** Custom… text-field placeholder when not picking a listed suggestion. */
  customPlaceholder: string;
  already: readonly string[];
  problem: (value: string) => string | undefined;
  normalize: (value: string) => string;
}>;

/**
 * Asks for one value from a suggestion list plus Custom…. Already-chosen
 * values are omitted from the list so a second pick cannot abort the run.
 *
 * @param ask - The command's questions.
 * @param opts - Suggestions, validation, and messages.
 * @returns The chosen, normalized value.
 */
async function askSuggestedValue(ask: Questions, opts: SuggestedValueAsk): Promise<string> {
  const suggestions = opts.suggestions.filter((value) => {
    return !opts.already.includes(opts.normalize(value));
  });
  const picked = await ask.select({
    name: opts.name,
    message: opts.message,
    flag: opts.flag,
    options: [
      ...suggestions.map((value) => {
        return { value, label: value };
      }),
      { value: CUSTOM, label: "Custom…" },
    ],
  });
  const raw =
    picked === CUSTOM
      ? await ask.text({
          name: opts.name,
          message: opts.message,
          flag: opts.flag,
          placeholder: opts.customPlaceholder,
          parse: (value) => {
            const problem = opts.problem(value);
            if (problem !== undefined) {
              return { ok: false, problem };
            }
            const normalized = opts.normalize(value);
            if (opts.already.includes(normalized)) {
              return { ok: false, problem: REDIRECT_URI_ALREADY_CHOSEN_REFUSAL.message };
            }
            return { ok: true, value: normalized };
          },
        })
      : opts.normalize(String(picked));
  if (opts.already.includes(raw)) {
    throw refusalError(REDIRECT_URI_ALREADY_CHOSEN_REFUSAL, {});
  }
  const problem = opts.problem(raw);
  if (problem !== undefined) {
    throw refusalError(REDIRECT_URI_PROMPT_INVALID_REFUSAL, { problem });
  }
  return opts.normalize(raw);
}

/**
 * Validates flag redirect URIs for a website callback.
 *
 * @param values - The URIs from `--redirect-uri`.
 * @returns The URIs as a non-empty tuple.
 */
function validatedRedirects(values: readonly string[]): readonly [string, ...string[]] {
  const uris: string[] = [];
  for (const value of values) {
    const problem = redirectUriProblem(value);
    if (problem !== undefined) {
      throw refusalError(REDIRECT_URI_INVALID_REFUSAL, { problem });
    }
    const normalized = normalizeRedirectUri(value);
    if (uris.includes(normalized)) {
      throw refusalError(REDIRECT_URI_DUPLICATE_REFUSAL, {});
    }
    uris.push(normalized);
  }
  const [first, ...rest] = uris;
  if (first === undefined) {
    throw refusalError(REDIRECT_URI_MISSING_REFUSAL, {});
  }
  return [first, ...rest];
}

/**
 * Asks for at least one redirect URI from the web suggestion list, then
 * optional more.
 *
 * @param ask - The command's questions.
 * @returns The URIs.
 */
async function askRedirects(ask: Questions): Promise<readonly [string, ...string[]]> {
  const profile = PRESET_PROFILES.web;
  const suggestions = profile.redirectSuggestions;
  const first = await askSuggestedValue(ask, {
    name: "redirect URI",
    message: "What is your app's sign-in callback URL?",
    flag: "--redirect-uri",
    suggestions,
    customPlaceholder: profile.customPlaceholder,
    already: [],
    problem: redirectUriProblem,
    normalize: normalizeRedirectUri,
  });
  const uris = [first];
  while (
    await ask.yesNo({
      name: "another redirect URI",
      message: "Add another redirect URI?",
      initialValue: false,
    })
  ) {
    uris.push(
      await askSuggestedValue(ask, {
        name: "redirect URI",
        message: "What is your app's sign-in callback URL?",
        flag: "--redirect-uri",
        suggestions,
        customPlaceholder: profile.customPlaceholder,
        already: uris,
        problem: redirectUriProblem,
        normalize: normalizeRedirectUri,
      }),
    );
  }
  return uris as [string, ...string[]];
}

/** The longest product name the API stores. */
const NAME_MAX = 256;

/** A product name, trimmed and bounded as the API bounds it. */
const NAME_SCHEMA = filled.pipe(
  z.string().refine((name) => {
    return [...name].length <= NAME_MAX;
  }, `it is longer than ${NAME_MAX} characters`),
);

/** Who `--name` says the product is. */
const NAME = {
  schema: NAME_SCHEMA,
  refusal: {
    message: "Invalid {input}: {problem}",
    hint: "Pass a product name of 1 to {max} characters.",
  },
  values: {
    max: NAME_MAX,
  },
} as const satisfies Refused<string>;

/** How a derived slug that is empty is refused. */
const EMPTY_SLUG_REFUSAL = {
  message:
    "Could not derive an application slug from that name. Choose a name with letters or digits",
  hint: "Pass a product name that includes a letter or digit.",
} as const satisfies Refusal;

/** How `--origin` is refused while spa is Coming soon. */
const ORIGIN_COMING_SOON_REFUSAL = {
  message: "--origin is not used for --preset web. Origins are coming soon with --preset spa",
  hint: "Drop --origin. Pass --redirect-uri for the website callback, or wait for --preset spa.",
} as const satisfies Refusal;

/** How a declared-app slug conflict is refused. */
const DECLARED_SLUG_REFUSAL = {
  message:
    "Slug {slug} already has a declared application at {path}. Edit that file and deploy, or choose another name",
  hint: "Pick another product name, or change the declared file and deploy.",
} as const satisfies Refusal;

/** How a missing ZITADEL_ISSUER is refused before questions or a dry run. */
const MISSING_ISSUER_REFUSAL = {
  message: "ZITADEL_ISSUER is not set for this environment",
  hint: "Set ZITADEL_ISSUER to the origin your app serves from (for example http://localhost:3000), or run `zitadel project create` first.",
} as const satisfies Refusal;

/** How missing required flags are refused in one shot. */
const MISSING_FLAGS_REFUSAL = {
  message: "Missing required flag {missing}",
  hint: "Pass every required flag, or run without --non-interactive to be asked.",
} as const satisfies Refusal;

/**
 * `zitadel application create` — declare a confidential web Application under
 * `.zitadel/applications/` and point its secret at a project variable. The
 * next steps are `variable set … --secret`, then preview and deploy. Spa and
 * native are listed as Coming soon.
 *
 * Local files only: takes `--env` / `--env-file` for issuer and project id,
 * not `--server`.
 */
export default class ApplicationCreate extends Telemetered(
  Promptable(Previewable(EnvironmentCommand)),
) {
  static override description =
    "Declare a web Application and confidential Client in the project (then set the secret and deploy).";
  static override group = CommandGroups.signIn;
  static override groupOrder = 20;

  static override examples = [
    '<%= config.bin %> application create --name "Acme Dashboard" --preset web --redirect-uri http://localhost:3000/auth/callback',
  ];

  static override flags = {
    name: Flags.custom<string>({ parse: reads(NAME) })({
      description: "Product name for the Application.",
    }),
    preset: Flags.custom<Preset>({})({
      options: [...PRESET_IDS],
      description: "Client kind (website backend; spa and native are coming soon).",
    }),
    "redirect-uri": Flags.custom<string>({ parse: reads(REDIRECT_URI) })({
      description: "Sign-in callback URL (repeatable).",
      multiple: true,
    }),
    origin: Flags.custom<string>({ parse: reads(ORIGIN) })({
      description: "Allowed browser origin; spa only when available (repeatable).",
      multiple: true,
    }),
  };

  /**
   * Local filesystem only: no remote `--server`. Environment flags still load
   * `.env` / `--env-file` for issuer, project id, and meta.source.
   */
  protected override servers(): ServerAddresses {
    return ZitadelRuntime;
  }

  /**
   * Says what would be written locally, without writing. Omits `client_id`
   * and `secret` — those are minted only on a real write. Loads oauth /
   * applications the same way apply does so broken or duplicate oauth refuses
   * before a dry-run success.
   *
   * @param input - The flags of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof ApplicationCreate>): Promise<CommandResult> {
    await refuseOutsideProject(
      this.folder,
      "declared applications live under .zitadel/applications/.",
    );
    const intended = await this.intended(flags);
    const store = new DiskStore(this.cwd);
    (await ZitadelConfig.loadKinds(store, ["applications", "oauth"]))
      .refuseBroken(store)
      .refuseSecondOAuth();
    const path = applicationPath(intended.slug);
    return dryRunResult({
      verb: "create",
      topic: "application",
      body: {
        path,
        application: declaredApplicationBody(intended),
        secret_variable: intended.secretVariable,
      },
      next: await this.realRun(),
    });
  }

  /**
   * Writes the declared application, enables oauth locally when needed, and
   * points at variable set + deploy. OAuth (and meta) run before the app file
   * so a mid-write failure cannot leave an orphan declared app that blocks
   * re-run.
   *
   * @param input - The flags of the run.
   * @returns The run's envelope.
   */
  protected async apply({ flags }: Admitted<typeof ApplicationCreate>): Promise<CommandResult> {
    await refuseOutsideProject(
      this.folder,
      "declared applications live under .zitadel/applications/.",
    );
    const intended = await this.intended(flags);
    const path = applicationPath(intended.slug);
    const projectId = this.environment.require("ZITADEL_PROJECT_ID");
    const origin = this.requireIssuer().replace(/\/$/, "");
    const oauthIssuer = `${origin}/__nextgen/oauth/${projectId}`;
    const clientId = randomUUID();

    const store = new DiskStore(this.cwd);
    const config = (await ZitadelConfig.loadKinds(store, ["applications", "oauth"]))
      .refuseBroken(store)
      .refuseSecondOAuth();

    const oauth = await ensureOauthEnabled(store, config, false);
    const oauthEnabledNow = oauth.switched;
    const written: string[] = [...oauth.written];

    const forApp = oauthEnabledNow
      ? (await ZitadelConfig.loadKinds(store, ["applications", "oauth"]))
          .refuseBroken(store)
          .refuseSecondOAuth()
      : config;

    const document = Application.create({
      path,
      body: declaredApplicationBody(intended, {
        clientId,
        secretVariable: intended.secretVariable,
      }),
    });

    const appChange = forApp.applications.put(document);
    written.push(...(await appChange.save(store)));

    const meta = MetaSchemas.of(this.cliVersion).only((file) => {
      return (
        file.path === `${META_SCHEMA_DIR}/application.json` ||
        file.path === `${META_SCHEMA_DIR}/oauth-settings.json`
      );
    });
    const metaWrites = await meta.write(this.folder, { dryRun: false });
    for (const artifact of metaWrites.written) {
      if (artifact.kind === "file") {
        written.push(artifact.path);
      }
    }

    this.annotate({
      preset: intended.preset,
      is_oauth_enabled_now: oauthEnabledNow,
    });

    const title = `Declared Application ${escapeControlCharacters(intended.name)} locally`;
    const oauthNote = oauthEnabledNow
      ? "Enabled the OAuth authorization server in local project config (takes effect on deploy)."
      : "OAuth authorization server was already enabled in local project config.";

    const variableSet = this.suggest({
      id: "variable:set",
      args: { name: intended.secretVariable },
      flags: { secret: true },
    });
    const deployPreview = this.suggest({ id: "deploy", flags: { dryRun: true } });
    const deploy = this.suggest({ id: "deploy", flags: { message: WHAT_CHANGED } });

    return {
      status: "ok",
      data: {
        title,
        path,
        application: {
          name: intended.name,
          slug: intended.slug,
        },
        client: {
          id: clientId,
          slug: "web",
          preset: intended.preset,
          type: "confidential",
          secret_variable: intended.secretVariable,
        },
        oauth_issuer: oauthIssuer,
        redirect_uris: [...intended.redirectUris],
        files_written: written,
        oauth_enabled: oauthEnabledNow,
      },
      summary: {
        title,
        sections: [],
        lines: [
          `Saved              ${escapeControlCharacters(path)}`,
          `Client             ${escapeControlCharacters(clientId)}  ${clientKindLabel()}`,
          "",
          `OAuth issuer       ${escapeControlCharacters(oauthIssuer)}`,
          `Client ID          ${escapeControlCharacters(clientId)}`,
          `Sign-in callback   ${intended.redirectUris.map((uri) => escapeControlCharacters(uri)).join(", ")}`,
          "",
          oauthNote,
          "",
          "The client secret is a project variable — set it next (not printed here):",
          `  ${escapeControlCharacters(intended.secretVariable)}`,
          "",
          "Saved locally. Preview and deploy, then test sign-in after deploy.",
          "To change the callback later, edit the file and redeploy.",
          "Use authorization code with PKCE in your login SDK.",
        ],
      },
      next: {
        actions: [
          "Set the client secret as a project variable.",
          "See the diff with a dry run, then deploy.",
          "Test sign-in after deploy.",
        ],
        commands: [variableSet, deployPreview, deploy],
      },
    };
  }

  /**
   * The environment's `ZITADEL_ISSUER`, or a refusal when it is missing.
   *
   * @returns The raw issuer value.
   */
  private requireIssuer(): string {
    const value = this.environment.values.ZITADEL_ISSUER?.value?.trim() ?? "";
    if (value === "") {
      throw refusalError(MISSING_ISSUER_REFUSAL, {});
    }
    return value;
  }

  /**
   * Settles name, preset, and redirects the same way for a dry run and a real
   * run. Non-interactive missing required flags are listed once. Checks that
   * need no answer (issuer, Coming-soon `--preset`) run before the first
   * question. Does not mint `client_id` — that happens only in {@link apply}.
   *
   * @param flags - The flags the command was given.
   * @returns The settled inputs.
   */
  private async intended(flags: Admitted<typeof ApplicationCreate>["flags"]): Promise<Intended> {
    this.requireIssuer();
    this.environment.require("ZITADEL_PROJECT_ID");

    const originsGiven = flags.origin ?? [];
    const redirectsGiven = flags.redirectUri ?? [];

    if (originsGiven.length > 0) {
      throw refusalError(ORIGIN_COMING_SOON_REFUSAL, {});
    }

    if (flags.preset !== undefined) {
      refuseComingSoon(flags.preset);
    }

    if (this.nonInteractive) {
      const missing: string[] = [];
      if (flags.name === undefined) {
        missing.push("--name");
      }
      if (flags.preset === undefined) {
        missing.push("--preset");
      }
      if (redirectsGiven.length === 0) {
        missing.push("--redirect-uri (repeat for more)");
      }
      if (missing.length > 0) {
        throw refusalError(MISSING_FLAGS_REFUSAL, { missing: missing.join(", ") });
      }
    }

    const { name, slug } = await this.settleNameAndSlug(flags.name);

    const preset: "web" =
      flags.preset !== undefined
        ? "web"
        : await askPreset({
            ask: this.ask,
            say: (text) => {
              this.ui.say(text);
            },
            retry: this.suggest({
              id: "application:create",
              flags: { preset: "web" },
            }),
          });

    const redirectUris =
      redirectsGiven.length > 0 ? validatedRedirects(redirectsGiven) : await askRedirects(this.ask);

    return {
      name,
      slug,
      preset,
      redirectUris,
      secretVariable: secretVariableFromSlug(slug),
    };
  }

  /**
   * Asks for (or takes) a product name whose derived slug is free in declared
   * application bodies (`Applications.find`), not merely as a filename.
   *
   * @param fromFlag - The `--name` value, when given.
   * @returns The settled name and slug.
   */
  private async settleNameAndSlug(
    fromFlag: string | undefined,
  ): Promise<{ name: string; slug: string }> {
    const store = new DiskStore(this.cwd);
    const applications = (await ZitadelConfig.loadKinds(store, ["applications"])).applications;

    const tryName = async (fixed: string | undefined): Promise<{ name: string; slug: string }> => {
      const name =
        fixed ??
        (await this.ask.text({
          name: "product name",
          message: "What's your product called?",
          flag: "--name",
          placeholder: "Acme Dashboard",
          parse: (raw) => {
            const parsed = NAME_SCHEMA.safeParse(raw);
            if (!parsed.success) {
              return {
                ok: false,
                problem: parsed.error.issues[0]?.message ?? "Enter a product name",
              };
            }
            if (raw.trim() === "") {
              return { ok: false, problem: "Enter a product name" };
            }
            return { ok: true, value: parsed.data };
          },
        }));

      const slug = slugFromDisplayName(name);
      if (slug === "") {
        throw refusalError(EMPTY_SLUG_REFUSAL, {});
      }

      const existing = applications.find(slug);
      if (existing !== undefined) {
        if (fixed !== undefined || this.nonInteractive) {
          throw refusalError(DECLARED_SLUG_REFUSAL, { slug, path: existing.path });
        }
        this.ui.say(
          `Slug ${slug} already has a declared application at ${existing.path}. Choose another product name.`,
        );
        return tryName(undefined);
      }
      return { name, slug };
    };

    return tryName(fromFlag);
  }
}

/**
 * Project-relative path for a declared application slug.
 *
 * @param slug - The application slug.
 * @returns `.zitadel/applications/<slug>.json`.
 */
function applicationPath(slug: string): string {
  return `${CONFIG_DIRECTORIES.applications}/${slug}.json`;
}
