import type {
  PublishSchema201,
  PublishSchemaBody,
  GetSchema200,
  ListSchemas200,
  ListSchemasParams,
} from "@zitadel/api/generated/model";
import { Paging } from "@zitadel/api/runtime/paging";

import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";
import { pagedFunctions, type ZitadelClient } from "@/lib/backend/client";
import { NotFoundError } from "@/lib/backend/errors";

/** What narrows and pages a list of schemas. */
export type SchemaQuery = Readonly<Omit<ListSchemasParams, "project_id">>;

/** A schema, as the list of them returns it. */
export type SchemaSummary = ListSchemas200["schemas"][number];

/** One page of schemas. */
export type SchemaPage = Page<SchemaSummary>;

/** A schema at one revision, as a read returns it. */
export type SchemaRecord = GetSchema200;

/** What creating a schema takes: the document. */
export type SchemaInput = Readonly<PublishSchemaBody>;

/** A schema revision as creation returns it. */
export type CreatedSchema = PublishSchema201;

/**
 * The user schemas of one project: listing them, reading one by id, by object
 * type or by revision id, and creating one.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to one project at construction, so a call carries only what
 * is specific to it.
 */
export class SchemaService extends ApiService {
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
   * List the schemas, across all pages.
   *
   * @param query - The filters the server narrows the list by.
   * @returns Every schema the filters leave.
   */
  async list(query: SchemaQuery = {}): Promise<readonly SchemaSummary[]> {
    return this.client.listSchemas.all(this.projectId, { ...query });
  }

  /**
   * List every revision of every schema, newest first within each schema.
   *
   * @param query - The filters the server narrows the schemas by.
   * @returns Every revision of every schema the filters leave.
   */
  async listAllRevisions(query: SchemaQuery = {}): Promise<readonly SchemaRecord[]> {
    const schemas = await this.list(query);
    const revisions = await Promise.all(
      schemas.map((schema) => {
        return this.client.listSchemaRevisions.all(this.projectId, schema.id, {});
      }),
    );
    return revisions.flat();
  }

  /**
   * List the schemas, a page at a time.
   *
   * @param query - The filters, the page size and the cursor to continue from.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The items read, and the cursor to the next page when one remains.
   */
  async page(query: SchemaQuery = {}, options: PageOptions = {}): Promise<SchemaPage> {
    const paging = new Paging(pagedFunctions.listSchemas);
    const pages = this.client.listSchemas.pages(this.projectId, { ...query });
    const collected = await paging.collect(pages, {
      all: options.all === true,
    });
    return {
      items: collected.items,
      next: collected.next,
    };
  }

  /**
   * Read one schema: by id at its newest revision, else by revision id, else
   * by object type at its newest revision. Each miss is a 404.
   *
   * @param reference - A schema id, a revision id (a URL among them), or an object type.
   * @returns The schema at the revision the reference names.
   * @throws NotFoundError when none of them names a schema.
   */
  async get(reference: string): Promise<SchemaRecord> {
    const byId = await missingOn404(() => this.client.getSchema(this.projectId, reference));
    if (byId !== undefined) {
      return byId;
    }
    const byRevision = await missingOn404(() => this.getRevision(reference));
    if (byRevision !== undefined) {
      return byRevision;
    }
    const first = await this.page({
      object_type: reference,
      limit: 1,
    });
    const current = first.items[0];
    if (current === undefined) {
      throw new NotFoundError(`No schema named "${reference}"`, {
        refused: "backend-schema-unnamed",
      });
    }
    return current;
  }

  /**
   * Read one revision of a schema, as a release pins it.
   *
   * @param revisionId - The revision to read.
   * @returns The revision.
   */
  async getRevision(revisionId: string): Promise<SchemaRecord> {
    return this.client.getSchemaRevision(this.projectId, revisionId);
  }

  /**
   * Create a schema revision.
   *
   * @param input - The schema document.
   * @returns The revision that was created.
   */
  async create(input: SchemaInput): Promise<CreatedSchema> {
    return this.client.publishSchema(this.projectId, input);
  }
}

/**
 * The answer of a read, or nothing when the server answers 404.
 *
 * @param read - The read.
 * @returns What it answered, or `undefined` on a 404.
 */
async function missingOn404<T>(read: () => Promise<T>): Promise<T | undefined> {
  try {
    return await read();
  } catch (error) {
    if (error instanceof NotFoundError && error.status === 404) {
      return undefined;
    }
    throw error;
  }
}
