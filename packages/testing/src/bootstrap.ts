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
 * Creates a project and sets its login config: `POST /projects` is
 * unauthenticated and mints the projectSecret used as the bearer for
 * everything else; the schema is set without `$id` so the server assigns an
 * opaque id.
 */
/**
 * The login config is served on the primary origins. A loopback origin is always admitted, so
 * listing this one opens nothing up.
 */
const FALLBACK_APP_ORIGIN = "http://localhost:3000";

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

  const schemaBody = getDefaultHumanUserSchemaBody({
    preset: options.preset,
    useCase: options.useCase,
  });
  const flowBody = getDefaultLoginFlow({
    preset: options.preset,
    useCase: options.useCase,
  });
  // One change, live on the project's primary origins when it returns.
  const config = await client.applyLoginConfig(
    { set: { schemas: [schemaBody], flow_definitions: [flowBody] } },
    { project_id: project.id },
  );
  const revisionOf = (kind: "schema" | "flow_definition"): string => {
    const resource = config.resources.find((item) => item.kind === kind);
    if (!resource) {
      throw new Error(`the login config holds no ${kind}`);
    }
    return resource.revision_id;
  };

  return {
    projectId: project.id,
    projectSecret: project.project_secret,
    previewSecret: project.preview_secret,
    schemaId: revisionOf("schema"),
    flowId: revisionOf("flow_definition"),
  };
}
