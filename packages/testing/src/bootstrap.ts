import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";
import {
  getDefaultHumanUserSchemaBody,
  getDefaultLoginFlow,
  type SetupPreset,
  type SetupUseCase,
} from "@zitadel/config/defaults";

export interface BootstrapProjectOptions {
  baseUrl: string;
  projectName?: string;
  /**
   * Origins of the apps that will proxy to this instance. The backend's
   * origin check rejects forwarded requests from unregistered origins.
   */
  appOrigins?: string[];
  preset?: SetupPreset;
  useCase?: SetupUseCase;
}

export interface BootstrappedProject {
  projectId: string;
  projectSecret: string;
  /** The browser-plane credential the server issues with every project. */
  previewSecret: string;
  schemaId: string;
  flowId: string;
}

const DEFAULT_PROJECT_NAME = "zitadel-testing";

/**
 * An apply needs a primary origin. A loopback origin is always admitted, so
 * listing this one opens nothing up.
 */
const FALLBACK_APP_ORIGIN = "http://localhost:3000";

/**
 * Server-side half of `zitadel project create`, without writing any file:
 * `POST /projects` is unauthenticated and mints the projectSecret used as the
 * bearer for everything else.
 */
export async function bootstrapProject(
  options: BootstrapProjectOptions,
): Promise<BootstrappedProject> {
  const { baseUrl } = options;
  const unauthenticated = createZitadelApi(new ZitadelClient({ baseUrl }));
  const project = await unauthenticated.createProject({
    name: options.projectName ?? DEFAULT_PROJECT_NAME,
    origins: (options.appOrigins?.length ? options.appOrigins : [FALLBACK_APP_ORIGIN]).map(
      (pattern) => ({
        pattern,
        kind: "primary" as const,
      }),
    ),
    seed_defaults: false,
  });
  const client = createZitadelApi(new ZitadelClient({ baseUrl, token: project.project_secret }));

  // One apply publishes the schema and the flow and makes them live. The
  // schema goes without `$id`, so the server assigns its opaque id; the flow
  // names it by `objectType`.
  await client.publishConfiguration(project.id, {
    bundle: {
      schemas: [
        getDefaultHumanUserSchemaBody({ preset: options.preset, useCase: options.useCase }),
      ],
      flow_definitions: [getDefaultLoginFlow({ preset: options.preset, useCase: options.useCase })],
    },
  });
  const served = await client.getConfiguration(project.id);
  const revisionOf = (kind: "schema" | "flow_definition"): string => {
    const pointer = served.resources.find((resource) => resource.kind === kind);
    if (pointer === undefined) {
      throw new Error(`bootstrap: the applied configuration serves no ${kind}`);
    }
    return pointer.revision_id;
  };

  return {
    projectId: project.id,
    projectSecret: project.project_secret,
    previewSecret: project.preview_secret,
    schemaId: revisionOf("schema"),
    flowId: revisionOf("flow_definition"),
  };
}
