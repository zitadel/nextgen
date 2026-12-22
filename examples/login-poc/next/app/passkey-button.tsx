"use client";

import { startTransition, useState } from "react";

import type { Passkey } from "@/lib/zitadel";

/** Asks the browser for the passkey and sends its answer to the action. */
export function PasskeyButton(props: {
  passkey: Passkey;
  action: (form: FormData) => void | Promise<void>;
  quiet?: boolean;
  children: string;
}) {
  const [failed, setFailed] = useState(false);
  async function prompt() {
    const { action, options } = props.passkey;
    const form = new FormData();
    try {
      const credential = (
        action === "create"
          ? await navigator.credentials.create({
              publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(
                options as unknown as PublicKeyCredentialCreationOptionsJSON,
              ),
            })
          : await navigator.credentials.get({
              publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(
                options as unknown as PublicKeyCredentialRequestOptionsJSON,
              ),
            })
      ) as PublicKeyCredential;
      form.set("credential", JSON.stringify(credential.toJSON()));
    } catch {
      setFailed(true);
      return;
    }
    startTransition(() => props.action(form));
  }
  return (
    <form action={prompt}>
      <button type="submit" className={props.quiet ? "quiet" : undefined}>
        {props.children}
      </button>
      <output>{failed ? "No passkey was used. Please try again." : ""}</output>
    </form>
  );
}
