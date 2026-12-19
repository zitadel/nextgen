import {
  ConfigurationService,
  FlowService,
  type LiveConfiguration,
  SchemaService,
  type ServedResourceKind,
  type ZitadelClient,
} from "@/lib/backend";

/**
 * A pinned revision's body, as the server stores it, for a kind `.zitadel/`
 * has a file for.
 */
export type RevisionBody =
  | Awaited<ReturnType<SchemaService["get"]>>["schema"]
  | Awaited<ReturnType<FlowService["get"]>>["flow_definition"];

/**
 * The configuration a project serves: which revision is live, the resources
 * it serves, and the body of each.
 *
 * @remarks
 * A Facade (Gang of Four) and {@link Publisher}'s read-side counterpart, so a
 * command that rebuilds `.zitadel/` from the server holds one object rather
 * than the services the walk from configuration to resource body needs. It
 * answers with the server's own bodies and words nothing, so the command
 * decides what a miss means.
 */
export class PublishedConfiguration {
  private readonly configuration: ConfigurationService;
  private readonly schemas: SchemaService;
  private readonly flows: FlowService;

  /**
   * Bind the configuration to one project.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project whose served configuration is read.
   */
  constructor(client: ZitadelClient, projectId: string) {
    this.configuration = new ConfigurationService(client, projectId);
    this.schemas = new SchemaService(client, projectId);
    this.flows = new FlowService(client, projectId);
  }

  /**
   * Fetch what the primary origins serve.
   *
   * @returns The revision and each resource it serves; the revision is `null`
   *   for a project nothing was applied to.
   */
  async fetchLive(): Promise<LiveConfiguration> {
    return this.configuration.get();
  }

  /**
   * Fetch the body of one resource revision the project serves, as the server
   * stores it.
   *
   * @param kind - The kind of resource.
   * @param revisionId - The revision served.
   * @returns The body, or undefined for a kind that cannot be rebuilt on disk yet.
   */
  async fetchRevision(
    kind: ServedResourceKind,
    revisionId: string,
  ): Promise<RevisionBody | undefined> {
    switch (kind) {
      case "schema": {
        const response = await this.schemas.get(revisionId);

        return response.schema;
      }
      case "flow_definition": {
        const response = await this.flows.get(revisionId);

        return response.flow_definition;
      }
      // A kind the server serves but `.zitadel/` has no file for yet.
      case "branding":
      case "idp":
      case "policy":
      case "oauth":
      case "application": {
        return undefined;
      }
    }
  }
}
