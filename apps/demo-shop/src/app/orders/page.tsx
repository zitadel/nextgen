import { redirect } from "next/navigation";

import { readNote } from "@/lib/session";
import { listOrders } from "@/lib/store";
import { currentSession } from "@/lib/web-session";

import { askSupport } from "./actions";

export default async function OrdersPage() {
  const session = await currentSession();
  if (session === undefined) {
    redirect("/signin?return_to=/orders");
  }
  const orders = listOrders(session.userId);
  return (
    <main style={{ padding: "48px", maxWidth: "720px", margin: "0 auto" }}>
      <header style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
        <h1 style={{ fontSize: "24px" }}>Your orders</h1>
        <form action="/signout" method="post">
          <button type="submit">Sign out</button>
        </form>
      </header>
      <ul style={{ listStyle: "none", padding: 0 }}>
        {orders.map((order) => {
          const note = readNote(session.userId, order.id);
          return (
            <li
              key={order.id}
              data-testid={`order-${order.id}`}
              data-status={order.status}
              style={{
                background: "white",
                borderRadius: "8px",
                padding: "16px",
                marginBottom: "12px",
              }}
            >
              <strong>{order.item}</strong> ${order.amount} · {order.status}
              {order.status === "paid" ? (
                <form action={askSupport} style={{ display: "inline", marginLeft: "12px" }}>
                  <input type="hidden" name="order_id" value={order.id} />
                  <button type="submit" data-testid={`refund-${order.id}`}>
                    {note?.status === "pending" ? "Check again" : "Ask support for a refund"}
                  </button>
                </form>
              ) : null}
              {note ? (
                <p data-testid={`note-${order.id}`} data-note={note.status}>
                  {note.text}{" "}
                  {note.approvalUrl ? (
                    <a href={note.approvalUrl} data-testid={`approval-${order.id}`}>
                      Approval
                    </a>
                  ) : null}
                </p>
              ) : null}
            </li>
          );
        })}
      </ul>
    </main>
  );
}
