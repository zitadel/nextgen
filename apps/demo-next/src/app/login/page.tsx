import { LoginWidget } from "./widget";

// POC for #3757: a signed-in user gets the login too. Its flow ends at once
// when the session meets the authentication policy, and asks for what is
// missing when it does not.
export default function LoginPage() {
  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        background: "#f3f4f6",
      }}
    >
      <LoginWidget />
    </main>
  );
}
