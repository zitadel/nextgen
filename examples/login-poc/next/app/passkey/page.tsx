import { redirect } from "next/navigation";

import { caller } from "@/lib/session";
import { addPasskey } from "@/lib/zitadel";

import { savePasskey } from "../actions";
import { PasskeyButton } from "../passkey-button";

export default async function PasskeyPage() {
  const person = await caller();
  if (!person) redirect("/sign-in");
  const { id, passkey } = await addPasskey(person);
  return (
    <>
      <h1>Add a passkey</h1>
      <p>Sign in next time with your fingerprint, face or screen lock.</p>
      <PasskeyButton passkey={passkey} action={savePasskey.bind(null, id)}>
        Create a passkey
      </PasskeyButton>
      <p className="foot">
        <a href="/">Not now</a>
      </p>
    </>
  );
}
