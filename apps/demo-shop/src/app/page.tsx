import { redirect } from "next/navigation";

import { config } from "@/config";
import { currentShopper } from "@/lib/web-session";

const ERRORS: Readonly<Record<string, string>> = {
  wrong_password: "That email and password do not match a Shop account.",
};

const field = { display: "block", width: "100%", padding: "8px", marginTop: "4px" } as const;

/**
 * Shop's front door. Shop had its own accounts before Zitadel, so it keeps its
 * own sign-in form beside "Sign in with Zitadel", the code flow, which appears
 * once Shop's `web` client is configured.
 */
export default async function HomePage({
  searchParams,
}: {
  searchParams: Promise<{ error?: string; return_to?: string }>;
}) {
  if (await currentShopper()) {
    redirect("/orders");
  }
  const { error, return_to: returnTo } = await searchParams;
  return (
    <main style={{ padding: "48px", maxWidth: "640px", margin: "0 auto" }}>
      <h1 style={{ fontSize: "28px" }}>Shop</h1>
      <p>Your orders, and a support agent that refunds them for you.</p>
      {error ? (
        <p role="alert" data-testid="sign-in-error">
          {ERRORS[error] ?? `Sign-in failed: ${error}`}
        </p>
      ) : null}
      <form
        action="/account/signin"
        method="post"
        style={{ display: "grid", gap: "12px", maxWidth: "320px" }}
      >
        <input type="hidden" name="return_to" value={returnTo ?? "/orders"} />
        <label>
          Email
          <input name="email" type="email" autoComplete="username" required style={field} />
        </label>
        <label>
          Password
          <input
            name="password"
            type="password"
            autoComplete="current-password"
            required
            style={field}
          />
        </label>
        <button type="submit" data-testid="shop-sign-in">
          Sign in
        </button>
      </form>
      {config.web.clientId ? (
        <p style={{ marginTop: "24px" }}>
          <a href="/signin" data-testid="sign-in">
            Sign in with Zitadel
          </a>
        </p>
      ) : null}
    </main>
  );
}
