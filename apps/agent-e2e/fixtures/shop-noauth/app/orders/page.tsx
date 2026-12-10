import { listOrders } from "@/lib/store";

export const dynamic = "force-dynamic";

export default function OrdersPage() {
  const orders = listOrders("demo");
  return (
    <main>
      <h1>Your orders</h1>
      <ul>
        {orders.map((order) => (
          <li key={order.id}>
            {order.item}: ${order.amount} ({order.status})
          </li>
        ))}
      </ul>
    </main>
  );
}
