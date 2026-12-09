import { redirect } from "next/navigation";

import { currentSession } from "@/lib/web-session";

export default async function HomePage({
  searchParams,
}: {
  searchParams: Promise<{ error?: string }>;
}) {
  if (await currentSession()) {
    redirect("/orders");
  }
  const { error } = await searchParams;
  return (
    <main style={{ padding: "48px", maxWidth: "640px", margin: "0 auto" }}>
      <h1 style={{ fontSize: "28px" }}>Shop</h1>
      <p>Your orders, and a support agent that refunds them for you.</p>
      {error ? <p role="alert">Sign-in failed: {error}</p> : null}
      <a href="/signin" data-testid="sign-in">
        Sign in
      </a>
    </main>
  );
}
