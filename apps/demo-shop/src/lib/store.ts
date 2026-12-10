/**
 * Shop's stores, orders and refunds, in memory. Every user starts with the
 * same three orders, one per decision the refund rules of the story make:
 * within the $500 limit, within $5,000 with an approval, and above it. Each
 * order belongs to one of Shop's two stores, and its id is unique across
 * users (`ord_8812_2`), so Zitadel's relations can name it (`order:ord_8812_2`).
 * Shop's own users have their orders from the start, so a store manager can
 * refund one; anyone else gets theirs on first sight. The data lives on
 * `globalThis`, so the pages, the API routes and the MCP route of one server
 * process share it. A serverless host runs several such processes, each with
 * its own copy, so refund ids are random rather than counted per process.
 */
import { randomUUID } from "node:crypto";

import { SHOP_USERS } from "./users";

export interface Store {
  readonly id: string;
  readonly name: string;
  /** Shop's ids of the users who run the store; Zitadel holds them as `manager` relations. */
  readonly managers: ReadonlyArray<string>;
}

/** Shop's stores. Cara runs Downtown; Harbor has no manager in Shop's own data. */
export const STORES: ReadonlyArray<Store> = [
  { id: "s1", name: "Downtown", managers: ["u_8814"] },
  { id: "s2", name: "Harbor", managers: [] },
];

export interface Order {
  readonly id: string;
  readonly userId: string;
  readonly storeId: string;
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

const SEED: ReadonlyArray<Pick<Order, "storeId" | "item" | "amount">> = [
  { storeId: "s1", item: "Rain jacket", amount: 120 },
  { storeId: "s1", item: "Espresso machine", amount: 600 },
  { storeId: "s2", item: "Road bike", amount: 6000 },
];

/**
 * The id of a user's `n`th order: `ord_8812_2` for Shop's `u_8812`, the last
 * six characters of any other id (a Zitadel user id is random there).
 */
export const orderIdOf = (userId: string, n: number): string =>
  `ord_${userId.replace(/^u_/, "").slice(-6).toLowerCase()}_${n}`;

const seedOrders = (userId: string): Order[] =>
  SEED.map((seed, index) => ({
    ...seed,
    id: orderIdOf(userId, index + 1),
    userId,
    currency: "USD",
    status: "paid",
  }));

interface Data {
  orders: Map<string, Order[]>;
  refunds: Refund[];
}

const holder = globalThis as typeof globalThis & { __shopStore?: Data };

const data = (): Data => {
  holder.__shopStore ??= {
    orders: new Map(SHOP_USERS.map((user) => [user.id, seedOrders(user.id)])),
    refunds: [],
  };
  return holder.__shopStore;
};

/** The user's orders, seeded on first sight. */
export function listOrders(userId: string): ReadonlyArray<Order> {
  const store = data();
  let orders = store.orders.get(userId);
  if (orders === undefined) {
    orders = seedOrders(userId);
    store.orders.set(userId, orders);
  }
  return orders;
}

export function getOrder(userId: string, orderId: string): Order | undefined {
  return listOrders(userId).find((order) => order.id === orderId);
}

/** Any user's order, by its id; for a store's manager. */
export function findOrder(orderId: string): Order | undefined {
  for (const orders of data().orders.values()) {
    const order = orders.find((entry) => entry.id === orderId);
    if (order !== undefined) {
      return order;
    }
  }
  return undefined;
}

/** Every order the store took, from all users Shop has seen. */
export function listStoreOrders(storeId: string): ReadonlyArray<Order> {
  return [...data().orders.values()].flat().filter((order) => order.storeId === storeId);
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
