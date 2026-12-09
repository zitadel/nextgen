import { ZitadelRuntime } from "@/lib/server";

import { Environment } from "@/lib/environment";
import { issuerFromPort, Orca } from "@/lib/orca";
import type { PatchContext } from "@/lib/orca/patchers/types";
import { Project } from "@/lib/project";
import { CliPackage } from "@/lib/upgrade";
import { Folder } from "@/lib/folder";

/**
 * Reconstructs a {@link PatchContext} from the on-disk project (config,
 * secret, scaffold manifest) plus fresh framework detection, so a patcher
 * repair can rebuild its plan. Used by the doctor checks' `fix` paths.
 * `preset`/`useCase` come back from `zitadel.json` and
 * `scaffoldedFramework` from the scaffold manifest, so the rebuilt plan
 * matches what setup originally emitted (a fresh-scaffolded app's home page
 * is part of the plan again, for example). Schema and flow config are
 * user-editable sync resources, not patcher inputs, so nothing here reads
 * them.
 *
 * The posture is restored as setup recorded it: a manifest-less scaffold
 * cannot answer the fresh-vs-pre-existing hinge, and it is always full-page
 * (ADR 044).
 *
 * The issuer is the one setup configured, else the one the scaffold's dev port
 * implies, else the framework's own URL; a file the resolver cannot read leaves
 * it to those fallbacks rather than failing the repair.
 */
export async function loadPatchContext(
  cwd: string,
  orca: Orca,
  cliVersion: string,
): Promise<PatchContext> {
  const config = await Project.at(Folder.of(cwd)).config();
  const secret = await Project.at(Folder.of(cwd)).secret();
  const framework = await orca.detect(Folder.of(cwd));
  const scaffold = await Orca.readManifest(Folder.of(cwd));
  const configured = await configuredIssuer(cwd);
  const issuerScaffold =
    configured === undefined ? await Orca.readManifest(Folder.of(cwd)) : undefined;
  const issuer =
    configured ??
    (typeof issuerScaffold?.dev_port === "number"
      ? issuerFromPort(issuerScaffold.dev_port)
      : framework.url);
  return {
    framework,
    rendererId: config.rendererId,
    issuer,
    server: typeof config.data.server === "string" ? config.data.server : "",
    defaultServer: ZitadelRuntime.DEFAULT,
    cliVersion,
    sdkVersion: CliPackage.at(cliVersion).selector(),
    scaffoldedFramework: scaffold?.scaffolded_framework,
    posture: scaffold?.posture ?? "page",
    preset: config.preset,
    useCase: config.useCase,
    project: {
      id: secret.data.project_id,
      project_secret: secret.data.project_secret,
      preview_secret: secret.data.preview_secret,
      origins: [
        ...(secret.data.primary_origins ?? []).map((pattern) => {
          return {
            pattern,
            kind: "primary" as const,
          };
        }),
        ...secret.data.preview_origins.map((pattern) => {
          return {
            pattern,
            kind: "preview" as const,
          };
        }),
      ],
      created_at: secret.data.created_at,
    },
  };
}

/**
 * The issuer setup recorded for the development project (`ZITADEL_ISSUER`),
 * from its files alone: the repair writes it into `.env.local` and
 * `.env.development.local`, so a production issuer exported in the shell, or a
 * `ZITADEL_ENV` naming another environment, must never stand in for it.
 * `undefined` when no file sets it, or one the resolver cannot read.
 */
export async function configuredIssuer(cwd: string): Promise<string | undefined> {
  return Environment.resolve({
    servers: ZitadelRuntime,
    cwd,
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
