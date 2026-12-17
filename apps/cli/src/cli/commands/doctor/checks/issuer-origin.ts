import {
  createZitadelClient,
  DeploymentService,
  OriginService,
  Origins,
  type ZitadelClient,
} from "@/lib/backend";
import { errorMessage, isCancellation } from "@/lib/errors";
import { Runtime } from "@/lib/runtime";
import { warnings } from "@/lib/ui";

import type { CheckContext, CheckOutcome, SanityCheck } from "./types";
import { Project, type ProjectSecret } from "@/lib/project";
import { Environment } from "@/lib/environment";
import { LocalRuntime, ZitadelRuntime } from "@/lib/server";
import type { Folder } from "@/lib/folder";

/** What {@link inspect} found: a pass, or the preview issuer `fix` makes primary. */
type Finding =
  | { readonly status: "pass"; readonly message: string }
  | {
      readonly status: "warn";
      readonly pattern: string;
      readonly server: string;
      readonly secret: ProjectSecret;
      readonly client: ZitadelClient;
    };

/**
 * Warns when the project has no primary origin but holds its issuer
 * (`ZITADEL_ISSUER`, the URL `project create` registers) as a preview origin, the way
 * The `setup` command of CLI 0.1.0 registered it. `deploy` lands only on primary origins,
 * so such a project cannot deploy, and `origin add --kind primary` refuses the
 * stored pattern. `--fix` makes it primary.
 *
 * It asks the server only when `.zitadel/secret` records the issuer that way,
 * as 0.1.0 wrote it, so doctor makes no request for any other project. The
 * project is the one `.zitadel/secret` names, on the server `zitadel.json`
 * names: doctor pins its own source to the local runtime URL.
 *
 * Implements {@link SanityCheck} directly, as `ClaimCheck` does: it is only
 * ever warn or pass. A server it cannot reach skips it, since doctor carries on
 * past a probe that fails.
 */
export class IssuerOriginCheck implements SanityCheck {
  readonly name = "issuer-origin";
  readonly path = ".zitadel/secret";

  async run(ctx: CheckContext): Promise<CheckOutcome> {
    const finding = await inspect(ctx.folder, ctx.signal);
    if (finding.status === "pass") {
      return {
        name: this.name,
        status: "pass",
        message: finding.message,
        path: this.path,
      };
    }
    return {
      name: this.name,
      status: "warn",
      message:
        `The project has no primary origin to deploy to: it holds ${finding.pattern} as a ` +
        "preview origin, as setup 0.1.0 registered it. Run " +
        `${ctx.suggest({
          id: "doctor",
          flags: { fix: true },
        })} to make it primary.`,
      details: {
        pattern: finding.pattern,
        server: finding.server,
      },
      path: this.path,
    };
  }

  /**
   * Makes the preview issuer primary on the server, then in `.zitadel/secret`.
   * The API has no kind change, and adding the pattern as primary conflicts
   * with the stored preview one, so it is removed and added back, which takes
   * consent. Should the add fail, the preview pattern is put back: a project
   * left with no origins admits no origin except a loopback origin. A primary
   * origin serves nothing until a deployment names it, so the newest primary
   * release, if there is one, is deployed again to land on it; otherwise a
   * warning says to deploy.
   */
  async fix(ctx: CheckContext): Promise<void> {
    if (ctx.dryRun) {
      return;
    }
    const finding = await inspect(ctx.folder, ctx.signal);
    if (finding.status === "pass") {
      return;
    }
    const { client, pattern, secret, server } = finding;
    const held = secret.data;
    const consent = await ctx.consent({
      verb: "replace",
      name: `replace the preview origin ${pattern} with a primary one`,
      message: `Replace the preview origin ${pattern} with a primary one in project ${held.project_id} on ${server.replace(/^https?:\/\//, "")}?`,
    });
    if (consent === undefined) {
      return;
    }
    await new OriginService(client, held.project_id).promote(pattern);
    await secret
      .with({
        primary_origins: [...held.primary_origins, pattern],
        preview_origins: held.preview_origins.filter((recorded) => {
          return recorded !== pattern;
        }),
      })
      .write();
    const extended = await new DeploymentService(client, held.project_id)
      .extendPrimary(pattern, `Made ${pattern} a primary origin`)
      .catch((error: unknown) => {
        if (isCancellation(error)) {
          throw error;
        }
        return undefined;
      });
    if (extended?.outcome !== "deployed" && extended?.outcome !== "unchanged") {
      warnings.report(
        `${pattern} is a primary origin now, but it serves nothing until a deployment names it: deploy in the app.`,
      );
    }
  }
}

/**
 * Reads the project's recorded origins and the server's, and finds whether the
 * configured issuer is held as a preview origin. A missing or unparseable
 * secret or config is the `secret` and `config` checks' to report, with a
 * repair path, so it passes here as skipped. Cancelling is not a check that
 * could not read: the person asked `doctor` to stop, so it stops rather than
 * passing a check it skipped.
 *
 * @param folder - The project folder.
 * @param signal - The run's cancellation.
 * @returns The finding.
 * @throws The cancellation, when the person stopped the run.
 */
async function inspect(folder: Folder, signal: AbortSignal): Promise<Finding> {
  const records = await Project.at(folder)
    .secret()
    .then(async (secret) => {
      return {
        secret,
        server: await LocalRuntime.addressFor(folder.rootDir, await Project.at(folder).server()),
      };
    })
    .catch(() => {
      return undefined;
    });
  if (records === undefined) {
    return {
      status: "pass",
      message: "Skipped: could not read the project files that record its origins",
    };
  }
  const { secret, server } = records;
  const issuer = await configuredIssuer(folder);
  if (issuer === undefined) {
    return {
      status: "pass",
      message: "Skipped: no file sets ZITADEL_ISSUER",
    };
  }
  const recorded = Origins.wrap([
    ...secret.data.primary_origins.map((pattern) => {
      return {
        pattern,
        kind: "primary",
      };
    }),
    ...secret.data.preview_origins.map((pattern) => {
      return {
        pattern,
        kind: "preview",
      };
    }),
  ]);
  if (recorded.heldAsPreview(issuer) === undefined) {
    return {
      status: "pass",
      message: `${issuer} is not recorded as a preview origin`,
    };
  }

  const client = createZitadelClient({
    userAgent: Runtime.current().userAgent(),
    baseUrl: server,
    token: secret.data.project_secret,
    signal,
  });
  const originService = new OriginService(client, secret.data.project_id);
  const read = await originService
    .list()
    .then((origins) => {
      return { origins };
    })
    .catch((error: unknown) => {
      if (isCancellation(error)) {
        throw error;
      }
      return { failure: error };
    });
  if ("failure" in read) {
    return {
      status: "pass",
      message: `Skipped: could not read the project's origins from ${server}: ${errorMessage(read.failure)}`,
    };
  }
  const { origins } = read;
  const pattern = origins.heldAsPreview(issuer);
  if (pattern !== undefined) {
    return {
      status: "warn",
      pattern,
      server,
      secret,
      client,
    };
  }
  return {
    status: "pass",
    message:
      origins.primary.length > 0
        ? "The project has a primary origin to deploy to"
        : `${issuer} is not a preview origin of the project`,
  };
}

/**
 * The issuer recorded for the development project (`ZITADEL_ISSUER`), from its
 * files alone: a production issuer exported in the shell, or a `ZITADEL_ENV`
 * naming another environment, must never stand in for it. `undefined` when no
 * file sets it, or one the resolver cannot read.
 *
 * @param folder - The project's folder.
 * @returns The issuer, if a file sets one.
 */
async function configuredIssuer(folder: Folder): Promise<string | undefined> {
  return Environment.resolve({
    servers: ZitadelRuntime,
    folder: folder,
    env: {},
  }).then(
    ({ values }) => {
      return values.ZITADEL_ISSUER?.value;
    },
    () => {
      return undefined;
    },
  );
}
