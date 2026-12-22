"use client";

import type { Passkey } from "@/lib/zitadel";

import { PasskeyButton } from "./passkey-button";

export function SecondStep(props: { passkey: Passkey; action: (form: FormData) => void }) {
  const create = props.passkey.action === "create";
  return (
    <>
      <h1>One more step</h1>
      <p>
        {create
          ? "This shop asks for a second proof. Set up a passkey now, and use it from then on."
          : "Confirm with your passkey to finish signing in."}
      </p>
      <PasskeyButton passkey={props.passkey} action={props.action}>
        {create ? "Set up a passkey" : "Use your passkey"}
      </PasskeyButton>
    </>
  );
}
