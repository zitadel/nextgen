import { randomUUID } from "node:crypto";
import { access } from "node:fs/promises";
import { join } from "node:path";

import { Flags } from "@oclif/core";
import { slugFromDisplayName } from "@zitadel/config/idp";
import { META_SCHEMA_DIR } from "@zitadel/config/meta-schemas";
import { z } from "zod";

import { CommandGroups } from "@/cli/commands/groups";
import { ChangeCommand } from "@/cli/commands/bases";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { filled, reads, type Refused } from "@/cli/core/flags";
import { refuseOutsideProject } from "@/cli/core/not-a-project";
import { Promptable } from "@/cli/core/promptable";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { MetaSchemas } from "@/lib/meta-schemas";
import { WHAT_CHANGED } from "@/lib/suggestion";
import { escapeControlCharacters } from "@/lib/terminal-text";
import {
  Application,
  CONFIG_DIRECTORIES,
  DiskStore,
  OAuthSettings,
  ZitadelConfig,
} from "@/lib/zitadel";

import {
  askPreset,
  clientKindLabel,
  declaredPreviewBody,
  type Intended,
  PRESET_IDS,
  type Preset,
  PRESET_PROFILES,
  secretVariableFromSlug,
} from "./create-preset";
import {
  askOrigins,
  askRedirects,
  ORIGIN,
  REDIRECT_URI,
  validatedOrigins,
  validatedRedirects,
} from "./create-uri";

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
    "Could not derive an application slug from that name. Choose a name with letters or digits.",
  hint: "Pass a product name that includes a letter or digit.",
} as const satisfies Refusal;

/** How `--origin` with web or native is refused. */
const ORIGIN_PRESET_REFUSAL = {
  message:
    "--origin only applies to browser-only apps (--preset spa). Remove it for --preset {preset}; other presets don't call Zitadel from the browser",
  hint: "Drop --origin, or wait until --preset spa is available.",
} as const satisfies Refusal;

/** How a declared-app path/slug conflict is refused. */
const DECLARED_SLUG_REFUSAL = {
  message:
    "Slug {slug} already has a declared application at {path}. Edit that file and deploy, or choose another name.",
  hint: "Pick another product name, or change the declared file and deploy.",
} as const satisfies Refusal;

/** How spa/native are refused until unlocked. */
const COMING_SOON_PRESET_REFUSAL = {
  message:
    "--preset {preset} is coming soon. Use --preset web for a website with a backend (confidential client, secret + PKCE).",
  hint: "Pass --preset web, or run without --non-interactive and pick Website with a backend.",
} as const satisfies Refusal;

/** How a missing ZITADEL_ISSUER is refused before questions or a dry run. */
const MISSING_ISSUER_REFUSAL = {
  message: "ZITADEL_ISSUER is not set for this environment",
  hint: "Set ZITADEL_ISSUER to the origin your app serves from (for example http://localhost:3000), or run setup first.",
} as const satisfies Refusal;

/** How missing required flags are refused in one shot. */
const MISSING_FLAGS_REFUSAL = {
  message: "Missing required flag {missing}",
  hint: "Pass every required flag, or run without --non-interactive to be asked.",
} as const satisfies Refusal;

/** Editor `$schema` pointer for a declared application file. */
const APPLICATION_SCHEMA_REF = "../meta/application.json";

/**
 * `zitadel application create` — declare a confidential web Application under
 * `.zitadel/applications/` and point its secret at a project variable. The
 * next steps are `variable set … --secret`, then preview and deploy. Spa and
 * native are listed as Coming soon.
 */
export default class ApplicationCreate extends Telemetered(Promptable(ChangeCommand)) {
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
   * Says what would be written locally, without writing.
   *
   * @param input - The flags of the run.
   * @returns The dry run's envelope.
   */
  protected async preview({ flags }: Admitted<typeof ApplicationCreate>): Promise<CommandResult> {
    await refuseOutsideProject(
      this.cwd,
      "declared applications live under .zitadel/applications/.",
    );
    const intended = await this.intended(flags);
    const path = applicationPath(intended.slug);
    const preview = declaredPreviewBody(intended);
    const webClient = preview.clients[0];
    return dryRunResult({
      verb: "create",
      topic: "application",
      body: {
        path,
        application: {
          ...preview,
          clients: [
            {
              ...webClient,
              client_id: intended.clientId,
              secret: `\${{ ${intended.secretVariable} }}`,
            },
          ],
        },
        secret_variable: intended.secretVariable,
      },
      next: await this.realRun(),
    });
  }

  /**
   * Writes the declared application, enables oauth locally when needed, and
   * points at variable set + deploy.
   *
   * @param input - The flags of the run.
   * @returns The run's envelope.
   */
  protected async apply({ flags }: Admitted<typeof ApplicationCreate>): Promise<CommandResult> {
    await refuseOutsideProject(
      this.cwd,
      "declared applications live under .zitadel/applications/.",
    );
    const intended = await this.intended(flags);
    const path = applicationPath(intended.slug);
    const projectId = this.environment.require("ZITADEL_PROJECT_ID");
    const origin = this.requireIssuer().replace(/\/$/, "");
    const oauthIssuer = `${origin}/__nextgen/oauth/${projectId}`;

    const store = new DiskStore(this.cwd);
    const config = (await ZitadelConfig.loadKinds(store, ["applications", "oauth"]))
      .refuseBroken(store)
      .refuseSecondOAuth();

    const document = Application.create({
      path,
      body: {
        $schema: APPLICATION_SCHEMA_REF,
        slug: intended.slug,
        name: intended.name,
        clients: [
          {
            slug: "web",
            type: "confidential",
            client_id: intended.clientId,
            secret: `\${{ ${intended.secretVariable} }}`,
            grant_types: ["authorization_code"],
            redirect_uris: [...intended.redirectUris],
          },
        ],
      },
    });

    const appChange = config.applications.put(document);
    const written: string[] = [...(await appChange.save(store))];

    // Reload so the application is "read" on disk; putting oauth on the
    // post-put config would try to create the application file again.
    const afterApp = (await ZitadelConfig.loadKinds(store, ["applications", "oauth"]))
      .refuseBroken(store)
      .refuseSecondOAuth();
    const oauthWritten = await this.ensureOauthEnabled(store, afterApp);
    const oauthEnabledNow = oauthWritten.length > 0;
    written.push(...oauthWritten);

    const meta = MetaSchemas.of(this.cliVersion).only((file) => {
      return (
        file.path === `${META_SCHEMA_DIR}/application.json` ||
        file.path === `${META_SCHEMA_DIR}/oauth-settings.json`
      );
    });
    const metaWrites = await meta.write(this.cwd, { dryRun: false });
    for (const artifact of metaWrites.written) {
      if (artifact.kind === "file") {
        written.push(artifact.path);
      }
    }

    this.annotate({
      preset: intended.preset,
      oauth_enabled: oauthEnabledNow,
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
          id: intended.clientId,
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
          `Client             ${escapeControlCharacters(intended.clientId)}  ${clientKindLabel("confidential")}`,
          "",
          `OAuth issuer       ${escapeControlCharacters(oauthIssuer)}`,
          `Client ID          ${escapeControlCharacters(intended.clientId)}`,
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
          "Preview the release, then deploy.",
          "Test sign-in after deploy.",
        ],
        commands: [variableSet, deployPreview, deploy],
      },
    };
  }

  /**
   * Turns the local oauth switch on when it is off (or missing).
   *
   * @param store - The project store.
   * @param config - Loaded applications + oauth config.
   * @returns Paths written for the oauth settings file.
   */
  private async ensureOauthEnabled(
    store: DiskStore,
    config: ZitadelConfig,
  ): Promise<readonly string[]> {
    const existing = config.oauth.all[0];
    const edit = existing === undefined ? undefined : existing.withEnabled(true);
    const document = edit?.document ?? OAuthSettings.enabled();
    const switched = edit?.changed !== false;
    if (!switched) {
      return [];
    }
    const change = config.oauth.put(document);
    return change.save(store);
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
   * Settles name, preset, redirects and ids the same way for a dry run and a
   * real run. Non-interactive missing required flags are listed once. Checks
   * that need no answer (issuer) run before the first question.
   *
   * @param flags - The flags the command was given.
   * @returns The settled inputs.
   */
  private async intended(flags: Admitted<typeof ApplicationCreate>["flags"]): Promise<Intended> {
    this.requireIssuer();
    this.environment.require("ZITADEL_PROJECT_ID");

    const originsGiven = flags.origin ?? [];
    const redirectsGiven = flags.redirectUri ?? [];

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

    const preset =
      flags.preset ??
      (await askPreset({
        ask: this.ask,
        say: (text) => {
          this.ui.say(text);
        },
        cwd: this.cwd,
        retry: this.suggest({
          id: "application:create",
          flags: { preset: "web" },
        }),
      }));

    this.refuseComingSoon(preset);

    if (originsGiven.length > 0 && preset !== "spa") {
      throw refusalError(ORIGIN_PRESET_REFUSAL, { preset });
    }

    const redirectUris =
      redirectsGiven.length > 0
        ? validatedRedirects(redirectsGiven, preset)
        : await askRedirects(this.ask, preset);

    const origins =
      preset !== "spa"
        ? []
        : originsGiven.length > 0
          ? validatedOrigins(originsGiven)
          : await askOrigins(this.ask, redirectUris[0]);

    return {
      name,
      slug,
      preset,
      redirectUris,
      origins,
      secretVariable: secretVariableFromSlug(slug),
      clientId: randomUUID(),
    };
  }

  /**
   * Asks for (or takes) a product name whose derived slug is free on disk.
   *
   * @param fromFlag - The `--name` value, when given.
   * @returns The settled name and slug.
   */
  private async settleNameAndSlug(
    fromFlag: string | undefined,
  ): Promise<{ name: string; slug: string }> {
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

      const path = applicationPath(slug);
      if (await pathExists(join(this.cwd, path))) {
        if (fixed !== undefined || this.nonInteractive) {
          throw refusalError(DECLARED_SLUG_REFUSAL, { slug, path });
        }
        this.ui.say(
          `Slug ${slug} already has a declared application at ${path}. Choose another product name.`,
        );
        return tryName(undefined);
      }
      return { name, slug };
    };

    return tryName(fromFlag);
  }

  /**
   * Refuses spa/native until those presets are unlocked.
   *
   * @param preset - The settled preset.
   */
  private refuseComingSoon(preset: Preset): void {
    if (PRESET_PROFILES[preset].comingSoon) {
      throw refusalError(COMING_SOON_PRESET_REFUSAL, { preset });
    }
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

/**
 * Whether a path exists on disk.
 *
 * @param absolute - Absolute filesystem path.
 * @returns True when the path is reachable.
 */
async function pathExists(absolute: string): Promise<boolean> {
  try {
    await access(absolute);
    return true;
  } catch {
    return false;
  }
}
