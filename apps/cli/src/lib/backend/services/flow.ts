import type {
  PublishFlowDefinition201,
  PublishFlowDefinitionBody,
  GetFlowDefinition200,
  ListFlowDefinitions200,
  ListFlowDefinitionsParams,
} from "@zitadel/api/generated/model";
import { Paging } from "@zitadel/api/runtime/paging";

import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";
import { pagedFunctions, type ZitadelClient } from "@/lib/backend/client";
import { NotFoundError } from "@/lib/backend/errors";

/** What narrows and pages a list of flow definitions. */
export type FlowQuery = Readonly<Omit<ListFlowDefinitionsParams, "project_id">>;

/** A flow definition, as the list of them returns it. */
export type FlowSummary = ListFlowDefinitions200["flow_definitions"][number];

/** One page of flow definitions. */
export type FlowPage = Page<FlowSummary>;

/** A flow definition revision, as a read returns it. */
export type FlowRecord = GetFlowDefinition200;

/** What creating a flow definition takes: the schema it pins and the flow itself. */
export type FlowInput = Readonly<Omit<PublishFlowDefinitionBody, "project_id">>;

/** A flow definition revision as creation returns it. */
export type CreatedFlow = PublishFlowDefinition201;

/**
 * The login flow definitions of one project: listing them, reading one by
 * revision id or by name, and creating one.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to one project at construction, so a call carries only what
 * is specific to it.
 */
export class FlowService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and the project every call concerns.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project every call concerns.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * List the flow definitions, across all pages.
   *
   * @param query - The filters the server narrows the list by.
   * @returns Every flow definition the filters leave.
   */
  async list(query: FlowQuery = {}): Promise<readonly FlowSummary[]> {
    return this.client.listFlowDefinitions.all(this.projectId, { ...query });
  }

  /**
   * List the flow definitions, a page at a time.
   *
   * @param query - The filters, the page size and the cursor to continue from.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The items read, and the cursor to the next page when one remains.
   */
  async page(query: FlowQuery = {}, options: PageOptions = {}): Promise<FlowPage> {
    const paging = new Paging(pagedFunctions.listFlowDefinitions);
    const pages = this.client.listFlowDefinitions.pages(this.projectId, { ...query });
    const collected = await paging.collect(pages, {
      all: options.all === true,
    });
    return {
      items: collected.items,
      next: collected.next,
    };
  }

  /**
   * Read one flow definition at its newest revision. An id is opaque, so there
   * is no shape to test for: the id is fetched first, and a 404 reads as "that
   * was a flow name", which the list resolves.
   *
   * @param reference - A flow definition id, or a flow name.
   * @returns The flow definition at its newest revision.
   * @throws NotFoundError when neither names a flow definition.
   */
  async get(reference: string): Promise<FlowRecord> {
    try {
      return await this.client.getFlowDefinition(this.projectId, reference);
    } catch (error) {
      if (!(error instanceof NotFoundError) || error.status !== 404) {
        throw error;
      }
    }
    const first = await this.page({
      name: reference,
      limit: 1,
    });
    const current = first.items[0];
    if (current === undefined) {
      throw new NotFoundError(`No flow definition named "${reference}"`, {
        refused: "backend-flow-unnamed",
      });
    }
    return current;
  }

  /**
   * Read one revision of a flow definition, as a release pins it.
   *
   * @param revisionId - The revision to read.
   * @returns The revision.
   */
  async getRevision(revisionId: string): Promise<FlowRecord> {
    return this.client.getFlowDefinitionRevision(this.projectId, revisionId);
  }

  /**
   * Create a flow definition revision.
   *
   * @param input - The schema the flow pins and the flow itself.
   * @returns The revision that was created.
   */
  async create(input: FlowInput): Promise<CreatedFlow> {
    return this.client.publishFlowDefinition(this.projectId, { ...input });
  }
}
