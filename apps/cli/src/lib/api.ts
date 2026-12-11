import {
  applyLoginConfig,
  getApplicationRevision,
  getAuthorizationModel,
  getBranding,
  getFlowDefinition,
  getIdpRevision,
  getLoginConfig,
  getOAuthSettings,
  getPolicyRevision,
  getProject,
  getReady,
  getSchema,
  listVariables,
} from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type { ApplyLoginConfigBody } from "@zitadel/api/generated/model";
import { ZitadelClient } from "@zitadel/api/runtime/client";

import type { Target } from "./environments.ts";
import type { LoginConfigApi } from "./live.ts";

/** The Zitadel API of one project, signed with its secret. */
export function connect(target: Target): LoginConfigApi {
  const client = new ZitadelClient({
    baseUrl: target.url,
    token: target.token,
    userAgent: "zitadel-cli",
  });
  const project = { project_id: target.projectId };

  return {
    getLoginConfig: () => getLoginConfig(client, project),
    readRevision(kind, revisionId) {
      switch (kind) {
        case "schema":
          return getSchema(client, revisionId, project);
        case "flow_definition":
          return getFlowDefinition(client, revisionId);
        case "branding":
          return getBranding(client, revisionId);
        case "oauth":
          return getOAuthSettings(client, revisionId);
        case "idp":
          return getIdpRevision(client, revisionId, project);
        case "application":
          return getApplicationRevision(client, revisionId, project);
        case "policy":
          return getPolicyRevision(client, revisionId, project);
        case "authorization":
          // A project has one model, read as it is live, not by revision.
          return getAuthorizationModel(client, project);
        case "email":
          // The API has no operation that reads email settings back.
          return Promise.resolve(undefined);
      }
    },
    // The files are the API's documents as an author wrote them; the server,
    // not the CLI's types, says whether each is well-formed.
    listVariables: () => listVariables(client, project),
    ready: async () => {
      await getReady(client);
    },
    getProject: () => getProject(client, target.projectId),
    applyLoginConfig: (body) => applyLoginConfig(client, body as ApplyLoginConfigBody, project),
  };
}
