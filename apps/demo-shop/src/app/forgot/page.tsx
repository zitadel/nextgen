import { LoginWidget } from "../login/widget";

/**
 * "Forgot password?" from Shop's `/login`: Zitadel's widget runs the
 * project's `recovery` flow, which mails a code to the user's verified email
 * and sets the new password. Then the browser signs in again from `/signin`.
 */
export default function ForgotPage() {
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
      <LoginWidget recovery />
      <a href="/signin">Back to sign in</a>
    </main>
  );
}
