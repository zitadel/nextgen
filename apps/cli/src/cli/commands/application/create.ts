import { randomUUID } from "node:crypto";

import { Flags } from "@oclif/core";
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
import { WHAT_CHANGED } from "@/lib/suggestion";
import { escapeControlCharacters } from "@/lib/terminal-text";
import {
  Application,
  CONFIG_DIRECTORIES,
  DiskStore,
  ensureOauthEnabled,
  ZitadelConfig,
} from "@/lib/zitadel";

import {
  askPreset,
  clientKindLabel,
  declaredApplicationBody,
  type Intended,
  PRESET_IDS,
  type Preset,
  refuseComingSoon,
  secretVariableFromSlug,
} from "./create-preset";
import { askRedirects, ORIGIN, REDIRECT_URI, validatedRedirects } from "./create-uri";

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
  hint: "Set ZITADEL_ISSUER to the origin your app serves from (for example http://localhost:3000), or run setup first.",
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
      this.cwd,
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
      this.cwd,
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
    const metaWrites = await meta.write(this.cwd, { dryRun: false });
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
          "Preview the release, then deploy.",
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
