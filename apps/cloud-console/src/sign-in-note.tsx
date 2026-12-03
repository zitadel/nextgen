/**
 * Under the cloud console's sign-in and sign-up: the way to Zitadel v4's own
 * sign-in, which stays at zitadel.com/login. A v4 customer who lands here by
 * habit finds it without trying their v4 password first, and the line shows
 * whatever happens, so it says nothing about which accounts exist.
 */
const V4_SIGN_IN = "https://zitadel.com/login";

export function SignInNote({ purpose }: { purpose: "login" | "register" }) {
  return (
    <p className="text-center text-muted-foreground text-sm">
      {purpose === "register" ? "Already a Zitadel v4 customer? " : "Looking for Zitadel v4? "}
      <a
        href={V4_SIGN_IN}
        className="text-foreground underline underline-offset-4 hover:opacity-80"
      >
        Sign in to Zitadel v4
      </a>
    </p>
  );
}

/**
 * Under Projects' first-project card, while the account has none: a Zitadel
 * v4 customer who signed up here by mistake, or to try it, sees an empty
 * account and may think their instances are gone. They are not: v4 keeps
 * them, at v4's own sign-in. The line shows to every new account, so it says
 * nothing about who is a v4 customer.
 */
export function NoProjectsNote() {
  return (
    <p className="text-muted-foreground text-sm">
      Already a Zitadel v4 customer? Your v4 instances stay in Zitadel v4, as they are.{" "}
      <a
        href={V4_SIGN_IN}
        className="text-foreground underline underline-offset-4 hover:opacity-80"
      >
        Sign in to Zitadel v4
      </a>
    </p>
  );
}
