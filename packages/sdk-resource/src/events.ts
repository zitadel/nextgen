/**
 * The project's events as a webhook destination delivers them: signed batches a server checks
 * before it acts on one, such as an approval that was granted.
 *
 * @packageDocumentation
 */

import { ZitadelInvalidSignature } from "./errors";

/**
 * One event of a delivery, as {@link ZitadelResource.verifyEvents} reads it.
 *
 * @example
 * ```ts
 * const event: ZitadelEvent = events[0];
 * if (event.type === "authz.approval.closed" && event.payload.status === "granted") {
 *   await resume(String(event.payload.decision_id));
 * }
 * ```
 */
export interface ZitadelEvent {
  /**
   * The event's id. A delivery that failed comes again, so an event can arrive more than once:
   * use the id to do its work once.
   */
  readonly id: string;
  /**
   * What happened, such as `authz.approval.closed`.
   */
  readonly type: string;
  /**
   * The event's category, such as `authz`.
   */
  readonly category: string;
  /**
   * When it happened.
   */
  readonly occurredAt: Date;
  /**
   * The chain it belongs to: for a decision's events, the decision's id.
   */
  readonly correlationId?: string;
  /**
   * The kind of thing it is about, such as `approval`.
   */
  readonly entityType?: string;
  /**
   * The id of the thing it is about, such as the approval's id.
   */
  readonly entityId?: string;
  /**
   * The user it concerns, when one.
   */
  readonly userId?: string;
  /**
   * The client that caused it, when one.
   */
  readonly clientId?: string;
  /**
   * What the event type records; the events reference documents each type's fields.
   */
  readonly payload: Readonly<Record<string, unknown>>;
}

/**
 * The options of {@link ZitadelResource.verifyEvents}.
 *
 * @example
 * ```ts
 * const options: ZitadelVerifyEventsOptions = { secret: process.env.ZITADEL_EVENTS_SECRET! };
 * ```
 */
export interface ZitadelVerifyEventsOptions {
  /**
   * The destination's signing secret, which Zitadel shows once when the destination is created.
   * Keep it out of code; read it from the environment.
   */
  readonly secret: string;
  /**
   * How old a delivery's signature may be, in milliseconds, so a captured request cannot be
   * replayed later.
   *
   * @defaultValue 300000
   */
  readonly toleranceMs?: number;
}

/**
 * The header a webhook destination signs its deliveries in: `t=<unix seconds>,v1=<hex>`, where
 * `v1` is the HMAC-SHA256 of `<t>.<body>` keyed with the destination's secret.
 */
const SIGNATURE_HEADER = "zitadel-signature";

/**
 * Bytes from hex, or `undefined` when the value is not hex.
 *
 * @param hex - The hex.
 * @returns The bytes.
 */
function fromHex(hex: string): Uint8Array<ArrayBuffer> | undefined {
  if (hex.length === 0 || hex.length % 2 !== 0 || !/^[0-9a-f]+$/i.test(hex)) {
    return undefined;
  }
  const bytes = new Uint8Array(hex.length / 2);
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = Number.parseInt(hex.slice(i * 2, i * 2 + 2), 16);
  }
  return bytes;
}

/**
 * Verifies a webhook delivery's signature and reads its events.
 *
 * @param request - The delivery.
 * @param options - The secret and the tolerance.
 * @param now - The time to check the signature's age against.
 * @returns The events, oldest first.
 */
export async function verifyEvents(
  request: Request,
  options: ZitadelVerifyEventsOptions,
  now: number = Date.now(),
): Promise<ZitadelEvent[]> {
  const header = request.headers.get(SIGNATURE_HEADER) ?? "";
  const parts = new Map(
    header.split(",").map((part) => {
      const at = part.indexOf("=");
      return [part.slice(0, at).trim(), part.slice(at + 1).trim()] as const;
    }),
  );
  const timestamp = parts.get("t") ?? "";
  const mac = fromHex(parts.get("v1") ?? "");
  if (!/^\d+$/.test(timestamp) || mac === undefined) {
    throw new ZitadelInvalidSignature("the delivery carries no Zitadel-Signature");
  }
  if (Math.abs(now - Number(timestamp) * 1000) > (options.toleranceMs ?? 300_000)) {
    throw new ZitadelInvalidSignature("the delivery's signature is too old");
  }
  const body = await request.text();
  const encoder = new TextEncoder();
  const key = await crypto.subtle.importKey(
    "raw",
    encoder.encode(options.secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["verify"],
  );
  // Web Crypto compares the MAC in constant time.
  if (!(await crypto.subtle.verify("HMAC", key, mac, encoder.encode(`${timestamp}.${body}`)))) {
    throw new ZitadelInvalidSignature("the delivery's signature does not match");
  }
  let delivery: { events?: unknown } | null;
  try {
    delivery = JSON.parse(body) as { events?: unknown } | null;
  } catch {
    throw new ZitadelInvalidSignature("the delivery is not JSON");
  }
  const events = delivery?.events;
  if (!Array.isArray(events)) {
    throw new ZitadelInvalidSignature("the delivery holds no events");
  }
  return events.map((raw: Record<string, unknown>) => {
    const text = (key: string): string | undefined =>
      typeof raw[key] === "string" && raw[key] !== "" ? (raw[key] as string) : undefined;
    const correlationId = text("correlation_id");
    const entityType = text("entity_type");
    const entityId = text("entity_id");
    const userId = text("user_id");
    const clientId = text("client_id");
    return {
      id: String(raw.id),
      type: String(raw.event_type),
      category: String(raw.category),
      occurredAt: new Date(String(raw.occurred_at)),
      ...(correlationId ? { correlationId } : {}),
      ...(entityType ? { entityType } : {}),
      ...(entityId ? { entityId } : {}),
      ...(userId ? { userId } : {}),
      ...(clientId ? { clientId } : {}),
      payload:
        raw.payload !== null && typeof raw.payload === "object"
          ? (raw.payload as Record<string, unknown>)
          : {},
    };
  });
}
