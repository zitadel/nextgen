"use client";

import { useActionState } from "react";

import { type LoginState, signIn } from "../actions";
import { PasskeyButton } from "../passkey-button";
import { SecondStep } from "../second-step";

export function SignInForm(props: { start: LoginState }) {
  const [state, action, pending] = useActionState(signIn, props.start);
  if (state.missing.length > 0 && state.passkey) {
    return <SecondStep passkey={state.passkey} action={action} />;
  }
  return (
    <>
      <h1>Sign in</h1>
      {state.error && (
        <p className="error" role="alert">
          {state.error}
        </p>
      )}
      {state.allowed.includes("password") && (
        <form action={action}>
          <label>
            Email
            <input
              name="email"
              type="email"
              autoComplete="username"
              defaultValue={state.email}
              required
            />
          </label>
          <label>
            Password
            <input name="password" type="password" autoComplete="current-password" required />
          </label>
          <button type="submit" disabled={pending}>
            Sign in
          </button>
        </form>
      )}
      {state.passkey && (
        <>
          <p className="or">or</p>
          <PasskeyButton passkey={state.passkey} action={action} quiet>
            Use a passkey
          </PasskeyButton>
        </>
      )}
      <p className="foot">
        New here? <a href="/sign-up">Create an account</a>
      </p>
    </>
  );
}
