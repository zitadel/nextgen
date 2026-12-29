import { listEvents } from "@zitadel/api/generated/endpoints/zitadelNextGen";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

/**
 * One thing that happened in a project, or that someone tried and was refused.
 */
export interface AuditEntry {
  /**
   * The entry's id.
   */
  id: string;
  /**
   * When it happened.
   */
  at: Date;
  /**
   * The id of the user who did it. Left out when nobody was signed in: the project secret, a
   * sign-in that failed, or Zitadel on its own.
   */
  who?: string;
  /**
   * The way in: `console`, `cli`, `mcp` for an agent, or `api` for any other call, an SDK's
   * included. Left out for what Zitadel did on its own. A later server may name another.
   */
  via?: "console" | "cli" | "mcp" | "api" | (string & {});
  /**
   * What happened, such as `project.updated`. When it was refused, the operation that was tried,
   * such as `updateProject`.
   */
  action: string;
  /**
   * What it happened to, such as `{ type: "project", id: "proj_123" }`. Left out when it is about
   * nothing in particular.
   */
  target?: {
    /**
     * The kind of thing, such as `project` or `user`.
     */
    type: string;
    /**
     * Its id.
     */
    id: string;
  };
  /**
   * Whether it was refused because the person's role doesn't allow it. Then nothing changed.
   */
  denied: boolean;
}

/**
 * Every category but `request`, which holds one event for each API call, reads included.
 */
const CATEGORIES = ["auth", "authz", "session", "admin", "entity", "policy", "signal"] as const;

/**
 * The newest `limit` entries of a project, newest first.
 */
export async function listAudit(
  client: ZitadelClient,
  projectId: string,
  limit: number,
  init: RequestInit,
): Promise<AuditEntry[]> {
  const entries: AuditEntry[] = [];
  let page_token: string | undefined;
  while (entries.length < limit) {
    const page = await listEvents(
      client,
      projectId,
      { category: [...CATEGORIES], limit: Math.min(limit - entries.length, 100), page_token },
      init,
    );
    for (const event of page.events) {
      const denied = event.event_type === "authz.denied";
      entries.push({
        id: event.id,
        at: new Date(event.occurred_at),
        who: event.actor_id || undefined,
        via: event.metadata?.invoked_by ?? (event.request_id ? "api" : undefined),
        action: denied ? event.payload.operation_id : event.event_type,
        target:
          event.entity_type && event.entity_id
            ? { type: event.entity_type, id: event.entity_id }
            : undefined,
        denied,
      });
    }
    page_token = page.next_page_token || undefined;
    if (!page_token) {
      break;
    }
  }
  return entries;
}
