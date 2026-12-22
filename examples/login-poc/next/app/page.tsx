import { caller } from "@/lib/session";

import { signOut } from "./actions";

export default async function HomePage() {
  const person = await caller();
  if (!person) {
    return (
      <>
        <h1>Welcome to the Shop</h1>
        <p>Sign in to see your orders.</p>
        <div className="stack">
          <a className="button" href="/sign-in">
            Sign in
          </a>
          <a className="button quiet" href="/sign-up">
            Create an account
          </a>
        </div>
      </>
    );
  }
  return (
    <>
      <h1>You're signed in</h1>
      <p>Hello, {person.name}.</p>
      <div className="stack">
        <a className="button" href="/passkey">
          Add a passkey
        </a>
        <form action={signOut}>
          <button type="submit" className="quiet">
            Sign out
          </button>
        </form>
      </div>
    </>
  );
}
