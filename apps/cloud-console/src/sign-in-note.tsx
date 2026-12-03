/**
 * Under the cloud console's sign-in and sign-up: the way to Zitadel v4's own
 * sign-in, which stays at zitadel.com/signin. A v4 customer who lands here by
 * habit finds it without trying their v4 password first, and the line shows
 * whatever happens, so it says nothing about which accounts exist.
 */
export function SignInNote({ purpose }: { purpose: "login" | "register" }) {
  return (
    <p className="text-center text-muted-foreground text-sm">
      {purpose === "register" ? "Already a Zitadel v4 customer? " : "Looking for Zitadel v4? "}
      <a
        href="https://zitadel.com/signin"
        className="text-foreground underline underline-offset-4 hover:opacity-80"
      >
        Sign in to Zitadel v4
      </a>
    </p>
  );
}
