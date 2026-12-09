// Orders and refunds, in memory. There are no accounts yet: everybody is
// "demo", which is what adding sign-in should fix.
export interface Order {
  id: string;
  customer: string;
  item: string;
  amount: number;
  status: "paid" | "refunded";
}

const orders: Order[] = [
  { id: "ord_1", customer: "demo", item: "Rain jacket", amount: 120, status: "paid" },
  { id: "ord_2", customer: "demo", item: "Espresso machine", amount: 600, status: "paid" },
  { id: "ord_3", customer: "demo", item: "Road bike", amount: 6000, status: "paid" },
];

export function listOrders(customer: string): Order[] {
  return orders.filter((order) => order.customer === customer);
}

export function refundOrder(customer: string, id: string): Order {
  const order = orders.find((candidate) => candidate.id === id && candidate.customer === customer);
  if (!order) {
    throw new Error(`no order ${id}`);
  }
  if (order.status === "refunded") {
    throw new Error(`order ${id} is already refunded`);
  }
  order.status = "refunded";
  return order;
}
