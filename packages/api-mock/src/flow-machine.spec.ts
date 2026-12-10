/**
 * The flow machine's transitions, driven through the machine directly: the SSO resolution branches
 * (area 3) and the other edges, the upsell pair included by injection.
 *
 * The machine routes but does not decide: the caller resolves the identity and
 * says which branch applies, mirroring the engine, so these send the outcome
 * rather than setting up accounts.
 */
import { createActor } from "xstate";
import { describe, expect, it } from "vitest";

import { PASSWORD_FIELD } from "./fixtures/login.js";
import { flowMachine, startFlowActor, type FlowStepName, type SsoOutcome } from "./flow-machine.js";

function atProvider(): ReturnType<typeof startFlowActor> {
  const actor = startFlowActor();
  actor.send({ type: "START", purpose: "login" });
  actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "google" });
  return actor;
}

function stepAfterReturn(outcome: SsoOutcome): FlowStepName {
  const actor = atProvider();
  actor.send({
    type: "PROVIDER_RETURN",
    fields: { email: "ada@example.test" },
    outcome: outcome,
  });
  return actor.getSnapshot().value as FlowStepName;
}

describe("the provider round trip", () => {
  it("sends the button to the provider, carrying which one was pressed", () => {
    const actor = atProvider();

    expect(actor.getSnapshot().value).toBe("sso-redirect");
    expect(actor.getSnapshot().context.ssoProviderId).toBe("google");
  });

  it("signs a linked identity straight in", () => {
    expect(stepAfterReturn("sso_authenticated")).toBe("done");
  });

  it("collects what the provider did not supply for a new identity", () => {
    expect(stepAfterReturn("sso_user_not_found")).toBe("register-sso");
  });

  it("stops at the conflict step when the email already has an account", () => {
    // Minting a second account for an email that already has one is the
    // outcome this branch exists to prevent.
    expect(stepAfterReturn("user_already_exists")).toBe("sso-conflict");
  });

  it("treats an unresolved return as a new identity rather than a sign-in", () => {
    // Failing closed: the worst reading of "we could not tell" is to sign
    // someone in, so an absent outcome must not reach `done`. The outcome is
    // omitted here on purpose -- supplying one would test the wrong thing.
    const actor = atProvider();
    actor.send({ type: "PROVIDER_RETURN", fields: {} });

    expect(actor.getSnapshot().value).toBe("register-sso");
  });

  it("treats an explicitly null outcome the same way", () => {
    const actor = atProvider();
    actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: null });

    expect(actor.getSnapshot().value).toBe("register-sso");
  });

  it("takes no client submit while the provider has the browser", () => {
    // The engine's callback is a GET the provider redirects to; there is no
    // client action that stands in for it.
    const actor = atProvider();
    actor.send({ type: "SUBMIT", action: "callback", fields: { email: "ada@example.test" } });

    expect(actor.getSnapshot().value).toBe("sso-redirect");
  });
});

describe("a failed provider return", () => {
  it("goes back to the step the provider was chosen on", () => {
    const actor = atProvider();
    actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: "error" });

    expect(actor.getSnapshot().value).toBe("identifier");
  });

  it("goes back to sign-up when that is where the button was", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "register" });
    actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "google" });
    actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: "error" });

    expect(actor.getSnapshot().value).toBe("register");
  });

  it("goes back to the conflict step when the second provider fails", () => {
    const actor = atProvider();
    actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: "user_already_exists" });
    actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "acme" });
    actor.send({ type: "PROVIDER_RETURN", fields: {}, outcome: "error" });

    expect(actor.getSnapshot().value).toBe("sso-conflict");
  });
});

describe("register-sso", () => {
  it("creates the account on submit", () => {
    const actor = atProvider();
    actor.send({
      type: "PROVIDER_RETURN",
      fields: {},
      outcome: "sso_user_not_found",
    });

    actor.send({ type: "SUBMIT", action: "submit", fields: { givenName: "Ada" } });

    expect(actor.getSnapshot().value).toBe("done");
    expect(actor.getSnapshot().context.capturedFields.givenName).toBe("Ada");
  });

  it("goes back to sign-in rather than registering when asked", () => {
    const actor = atProvider();
    actor.send({
      type: "PROVIDER_RETURN",
      fields: {},
      outcome: "sso_user_not_found",
    });

    actor.send({ type: "SUBMIT", action: "sign_in", fields: {} });

    expect(actor.getSnapshot().value).toBe("identifier");
  });
});

describe("sso-conflict", () => {
  const conflicted = () => {
    const actor = atProvider();
    actor.send({
      type: "PROVIDER_RETURN",
      fields: { email: "ada@example.test" },
      outcome: "user_already_exists",
    });
    return actor;
  };

  it("accepts a password and signs in", () => {
    const actor = conflicted();

    actor.send({
      type: "SUBMIT",
      action: "submit",
      fields: { [PASSWORD_FIELD]: "correct-horse-battery-staple" },
    });

    expect(actor.getSnapshot().value).toBe("done");
  });

  it("hands a passkey to the passkey step rather than completing on its own", () => {
    const actor = conflicted();

    actor.send({ type: "SUBMIT", action: "passkey", fields: {} });

    expect(actor.getSnapshot().value).toBe("passkey-login");
  });

  it("offers a way back to sign-in", () => {
    const actor = conflicted();

    actor.send({ type: "SUBMIT", action: "sign_in", fields: {} });

    expect(actor.getSnapshot().value).toBe("identifier");
  });

  it("rotates the session token on every hop, as the engine does", () => {
    const actor = atProvider();
    const atRedirect = actor.getSnapshot().context.sessionToken;
    actor.send({
      type: "PROVIDER_RETURN",
      fields: {},
      outcome: "user_already_exists",
    });

    expect(actor.getSnapshot().context.sessionToken).not.toBe(atRedirect);
  });
});

/** A user who typed their email and pressed a provider button on the password step. */
function returnFromPassword(outcome: SsoOutcome | "error"): FlowStepName {
  const actor = startFlowActor();
  actor.send({ type: "START", purpose: "login" });
  actor.send({ type: "SUBMIT", action: "submit", fields: { email: "ada@example.test" } });
  actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "google" });
  actor.send({ type: "PROVIDER_RETURN", fields: { email: "ada@example.test" }, outcome });
  return actor.getSnapshot().value as FlowStepName;
}

describe("a return from the provider pressed on the password step", () => {
  it("signs a linked identity in", () => {
    expect(returnFromPassword("sso_authenticated")).toBe("done");
  });

  it("explains a collision on the conflict step, as the engine's written route does", () => {
    expect(returnFromPassword("user_already_exists")).toBe("sso-conflict");
  });

  it("restarts the flow for an unknown provider account, because the attempt is bound to a user", () => {
    expect(returnFromPassword("sso_user_not_found")).toBe("identifier");
  });

  it("goes back to the password step when the provider fails", () => {
    expect(returnFromPassword("error")).toBe("password");
  });

  it("still collects an unknown provider account on the entry step", () => {
    expect(stepAfterReturn("sso_user_not_found")).toBe("register-sso");
  });
});

/**
 * The mock offers provider buttons on every step in `PROVIDER_STEPS`
 * (`sso-providers.ts`), so every one of those steps has to act on the press.
 * A step that advertises a button and then falls through to its own default
 * reports a journey the engine would never produce.
 */
describe("every step that offers providers acts on the press", () => {
  it("leaves for the provider from sign-up, not the password step", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "register" });
    actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "google" });

    expect(actor.getSnapshot().value).toBe("sso-redirect");
    expect(actor.getSnapshot().context.ssoProviderId).toBe("google");
  });

  it("leaves for the provider from the password step, rather than signing in", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "login" });
    actor.send({ type: "SUBMIT", action: "submit", fields: { email: "ada@example.test" } });
    expect(actor.getSnapshot().value).toBe("password");

    actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "google" });

    expect(actor.getSnapshot().value).toBe("sso-redirect");
  });

  it("leaves for the provider from the conflict step, rather than signing in", () => {
    const actor = atProvider();
    actor.send({
      type: "PROVIDER_RETURN",
      fields: { email: "ada@example.test" },
      outcome: "user_already_exists",
    });
    actor.send({ type: "SUBMIT", action: "sso", fields: {}, sso_provider_id: "acme" });

    expect(actor.getSnapshot().value).toBe("sso-redirect");
    expect(actor.getSnapshot().context.ssoProviderId).toBe("acme");
  });
});

describe("the edges outside the provider round trip", () => {
  it.each<[string, FlowStepName]>([["passkey", "passkey-login"]])(
    "routes the %s action from the identifier step",
    (action, expected) => {
      const actor = startFlowActor();
      actor.send({ type: "START", purpose: "login" });
      actor.send({ type: "SUBMIT", action, fields: {} });

      expect(actor.getSnapshot().value).toBe(expected);
    },
  );

  it("cancels a passkey sign-in back to the identifier step", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "login" });
    actor.send({ type: "SUBMIT", action: "passkey", fields: {} });
    actor.send({ type: "SUBMIT", action: "cancel", fields: {} });

    expect(actor.getSnapshot().value).toBe("identifier");
  });

  it("goes back to idle on RESET from the identifier step", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "login" });
    actor.send({ type: "RESET" });

    expect(actor.getSnapshot().value).toBe("idle");
  });

  // The default flow no longer reaches the upsell pair, so it is entered by injection, which is
  // what the machine's own comment keeps it for.
  it.each<[string, FlowStepName]>([
    ["skip", "done"],
    ["submit", "passkey-setup"],
  ])("leaves the passkey upsell by %s for %s", (action, expected) => {
    const context = startFlowActor().getSnapshot().context;
    const actor = createActor(flowMachine, {
      snapshot: flowMachine.resolveState({ value: "passkey-upsell", context }),
    }).start();
    actor.send({ type: "SUBMIT", action, fields: {} });

    expect(actor.getSnapshot().value).toBe(expected);
  });

  it("finishes the passkey setup", () => {
    const context = startFlowActor().getSnapshot().context;
    const actor = createActor(flowMachine, {
      snapshot: flowMachine.resolveState({ value: "passkey-setup", context }),
    }).start();
    actor.send({ type: "SUBMIT", action: "submit", fields: {} });

    expect(actor.getSnapshot().value).toBe("done");
  });
});

describe("sign-up verification and password recovery", () => {
  function atPassword() {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "login" });
    actor.send({ type: "SUBMIT", action: "submit", fields: { email: "ada@example.test" } });
    return actor;
  }

  it("verifies the address after the sign-up's password", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "register" });
    actor.send({ type: "SUBMIT", action: "submit", fields: { email: "ada@example.test" } });
    actor.send({ type: "SUBMIT", action: "submit", fields: {} });
    expect(actor.getSnapshot().value).toBe("verify");

    // A resend stays; the code ends the flow.
    actor.send({ type: "SUBMIT", action: "verify", fields: {} });
    expect(actor.getSnapshot().value).toBe("verify");
    actor.send({ type: "SUBMIT", action: "verify", fields: {}, attested: true });
    expect(actor.getSnapshot().value).toBe("done");
  });

  it("resets a password from the password step's link", () => {
    const actor = atPassword();
    actor.send({ type: "SUBMIT", action: "recover", fields: {} });
    expect(actor.getSnapshot().value).toBe("forgot");
    expect(actor.getSnapshot().context.purpose).toBe("recovery");
    expect(actor.getSnapshot().context.codeSent).toBe(false);

    actor.send({ type: "SUBMIT", action: "send", fields: { email: "ada@example.test" } });
    expect(actor.getSnapshot().value).toBe("forgot");
    expect(actor.getSnapshot().context.codeSent).toBe(true);

    actor.send({ type: "SUBMIT", action: "send", fields: {}, attested: true });
    expect(actor.getSnapshot().value).toBe("new_password");
    actor.send({ type: "SUBMIT", action: "submit", fields: {} });
    expect(actor.getSnapshot().value).toBe("done");
  });

  it("asks a user with an authenticator app for its code too", () => {
    const actor = atPassword();
    actor.send({ type: "SUBMIT", action: "recover", fields: {} });
    actor.send({ type: "SUBMIT", action: "send", fields: { email: "ada@example.test" } });
    actor.send({
      type: "SUBMIT",
      action: "send",
      fields: {},
      attested: true,
      outcome: "totp_required",
    });
    expect(actor.getSnapshot().value).toBe("totp");
    actor.send({ type: "SUBMIT", action: "check", fields: {}, attested: true });
    expect(actor.getSnapshot().value).toBe("new_password");
  });

  it("does not take a code before one was mailed", () => {
    const actor = startFlowActor();
    actor.send({ type: "START", purpose: "recovery" });
    expect(actor.getSnapshot().value).toBe("forgot");
    actor.send({ type: "SUBMIT", action: "send", fields: {}, attested: true });
    expect(actor.getSnapshot().value).toBe("forgot");
    expect(actor.getSnapshot().context.codeSent).toBe(true);
  });

  it.each<[string, FlowStepName, string]>([
    ["sign_in", "identifier", "login"],
    ["back", "password", "login"],
  ])("leaves recovery with %s", (action, expected, purpose) => {
    const actor = atPassword();
    actor.send({ type: "SUBMIT", action: "recover", fields: {} });
    actor.send({ type: "SUBMIT", action, fields: {} });
    expect(actor.getSnapshot().value).toBe(expected);
    expect(actor.getSnapshot().context.purpose).toBe(purpose);
  });
});
