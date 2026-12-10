import { LoginWidget } from "./widget";

/**
 * The page the project's issuer sends the browser to, with `?auth_request=…`:
 * the widget signs the user in and hands the request back to the issuer, which
 * returns to `/callback` with a code.
 */
export default function LoginPage() {
  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        justifyContent: "center",
        gap: "16px",
      }}
    >
      <LoginWidget />
      <a href="/forgot" data-testid="forgot-password">
        Forgot password?
      </a>
    </main>
  );
}
