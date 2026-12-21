import { api } from "@/api/zitadel";
import { readAllPages } from "@/lib/paging";
import { HttpForbiddenError } from "@zitadel/api/runtime/fetch";
import type { UserSchema, SchemaEntry, SchemaRevision } from "./model";

/** Every user schema in the project, at its newest revision. */
export async function fetchAllSchemas(projectId: string): Promise<SchemaEntry[]> {
  const entries = await readAllPages(async (pageToken) => {
    const page = await api.listSchemas(projectId, {
      kind: "user-schema",
      limit: 100,
      page_token: pageToken,
    });
    return { items: page.schemas, next: page.next_page_token };
  });
  return entries.map((entry) => ({
    id: entry.revision_id,
    schema: entry.schema as UserSchema,
    createdAt: entry.metadata.created_at,
  }));
}

/** The user schema of an object type, at its newest revision; `undefined` when there is none. */
async function fetchLatestSchema(projectId: string, objectType: string) {
  const page = await api.listSchemas(projectId, {
    kind: "user-schema",
    object_type: objectType,
    limit: 1,
  });
  return page.schemas[0];
}

/** The revision id of a schema's newest revision, by its object type; `undefined` when it has none. */
export async function fetchLatestSchemaId(
  projectId: string,
  objectType: string,
): Promise<string | undefined> {
  return (await fetchLatestSchema(projectId, objectType))?.revision_id;
}

/**
 * Every revision of the schema of an object type, newest first. `inUse` also
 * asks whether any user is on each revision, which needs read on the whole
 * project; refused, the plain history stands in.
 */
export async function fetchSchemaRevisions(
  projectId: string,
  objectType: string,
  { inUse = false }: { inUse?: boolean } = {},
): Promise<SchemaRevision[]> {
  const latest = await fetchLatestSchema(projectId, objectType);
  if (!latest) return [];
  const readRevisions = (expand: boolean) =>
    readAllPages(async (pageToken) => {
      const page = await api.listSchemaRevisions(projectId, latest.id, {
        ...(expand ? { expand: ["in_use" as const] } : {}),
        limit: 100,
        page_token: pageToken,
      });
      return { items: page.revisions, next: page.next_page_token };
    });
  let entries: Awaited<ReturnType<typeof readRevisions>>;
  try {
    entries = await readRevisions(inUse);
  } catch (cause) {
    if (!inUse || !(cause instanceof HttpForbiddenError)) throw cause;
    entries = await readRevisions(false);
  }
  return entries.map((entry) => ({
    id: entry.revision_id,
    createdAt: entry.metadata.created_at,
    ...(entry.metadata.in_use === undefined ? {} : { inUse: entry.metadata.in_use }),
  }));
}
