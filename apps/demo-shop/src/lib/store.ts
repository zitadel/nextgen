/**
 * Shop's orders and refunds, in memory. Every user starts with the same three
 * orders, one per decision the refund rules of the story make: within the
 * $500 limit, within $5,000 with an approval, and above it. The data lives on
 * `globalThis`, so the pages, the API routes and the MCP route of one server
 * process share it. A serverless host runs several such processes, each with
 * its own copy, so ids are random rather than counted per process.
 */
import { randomUUID } from "node:crypto";

export interface Order {
  readonly id: string;
  readonly userId: string;
  readonly item: string;
  readonly amount: number;
  readonly currency: "USD";
  readonly status: "paid" | "refunded";
  readonly refundId?: string;
}

export interface Refund {
  readonly id: string;
  readonly orderId: string;
  readonly userId: string;
  readonly amount: number;
  /** The client that refunded, and who it acted for. */
  readonly by: string;
  readonly at: string;
  /** Zitadel's signed record of the decision that allowed it; `verifyReceipt` checks it later. */
  readonly receipt: string;
}

const SEED: ReadonlyArray<Pick<Order, "id" | "item" | "amount">> = [
  { id: "ord_1", item: "Rain jacket", amount: 120 },
  { id: "ord_2", item: "Espresso machine", amount: 600 },
  { id: "ord_3", item: "Road bike", amount: 6000 },
];

interface Data {
  orders: Map<string, Order[]>;
  refunds: Refund[];
}

const holder = globalThis as typeof globalThis & { __shopStore?: Data };

const data = (): Data => {
  holder.__shopStore ??= { orders: new Map(), refunds: [] };
  return holder.__shopStore;
};

/** The user's orders, seeded on first sight. */
export function listOrders(userId: string): ReadonlyArray<Order> {
  const store = data();
  let orders = store.orders.get(userId);
  if (orders === undefined) {
    orders = SEED.map((seed) => ({ ...seed, userId, currency: "USD", status: "paid" }));
    store.orders.set(userId, orders);
  }
  return orders;
}

export function getOrder(userId: string, orderId: string): Order | undefined {
  return listOrders(userId).find((order) => order.id === orderId);
}

export class RefundError extends Error {
  override readonly name = "RefundError";
}

/** Refund an order in full. Throws {@link RefundError} for an unknown or already refunded order. */
export function refund(userId: string, orderId: string, by: string, receipt: string): Refund {
  const store = data();
  const orders = store.orders.get(userId) ?? [];
  const index = orders.findIndex((order) => order.id === orderId);
  const order = orders[index];
  if (order === undefined) {
    throw new RefundError(`no order ${orderId}`);
  }
  if (order.status === "refunded") {
    throw new RefundError(`order ${orderId} is already refunded`);
  }
  const done: Refund = {
    id: `re_${randomUUID().replaceAll("-", "").slice(0, 16)}`,
    orderId,
    userId,
    amount: order.amount,
    by,
    at: new Date().toISOString(),
    receipt,
  };
  orders[index] = { ...order, status: "refunded", refundId: done.id };
  store.refunds.push(done);
  return done;
}

export function listRefunds(userId?: string): ReadonlyArray<Refund> {
  const all = data().refunds;
  return userId === undefined ? all : all.filter((entry) => entry.userId === userId);
}

/** Forget everything; for tests. */
export function resetStore(): void {
  holder.__shopStore = undefined;
}
