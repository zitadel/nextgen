"use client";

import Script from "next/script";
import { useActionState } from "react";

import { type LoginState, signIn, signUp } from "../actions";
import { SecondStep } from "../second-step";

export function SignUpForm(props: { siteKey: string }) {
  const [state, action, pending] = useActionState(
    (state: LoginState | null, form: FormData) =>
      state?.passkey ? signIn(state, form) : signUp(state, form),
    null,
  );
  if (state?.passkey) return <SecondStep passkey={state.passkey} action={action} />;
  return (
    <>
      <Script src="https://challenges.cloudflare.com/turnstile/v0/api.js" />
      <h1>Create an account</h1>
      {state?.error && (
        <p className="error" role="alert">
          {state.error}
        </p>
      )}
      <form action={action}>
        <label>
          Email
          <input
            name="email"
            type="email"
            autoComplete="username"
            defaultValue={state?.email}
            required
          />
        </label>
        <label>
          Password
          <input name="password" type="password" autoComplete="new-password" required />
        </label>
        <div className="cf-turnstile" data-sitekey={props.siteKey} />
        <button type="submit" disabled={pending}>
          Create account
        </button>
      </form>
      <p className="foot">
        Have an account? <a href="/sign-in">Sign in</a>
      </p>
    </>
  );
}
