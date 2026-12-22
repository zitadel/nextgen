import { describe, expect, it } from "vitest";

import { FlowDriver, type FlowAction, type FlowStep } from "../../../src/flow/driver";
import { chooseAction, lacking } from "../../../src/flow/walk";
import { Person, type Holds } from "../../../src/login";
import { asksForHeldPassword, type AskedField } from "../../../src/values";

const email: AskedField = { name: "email", type: "email", autocomplete: "username" };
const currentPassword: AskedField = {
  name: "x-auth-methods#password",
  type: "password",
  autocomplete: "current-password",
};
const newPassword: AskedField = { ...currentPassword, autocomplete: "new-password" };

const submit: FlowAction = { name: "submit", kind: "submit", primary: true };
const passkey: FlowAction = { name: "passkey", kind: "passkey" };
const createPasskey: FlowAction = { name: "passkey_register", kind: "passkey_register" };
const skip: FlowAction = { name: "skip", kind: "navigate" };
const register: FlowAction = { name: "register", kind: "navigate" };
const emailFallback: FlowAction = { name: "email_fallback", kind: "navigate" };

function step(name: string, fields: AskedField[], actions: FlowAction[]): FlowStep {
  return { name, purpose: "login", fields, actions, gates: {} };
}

const nothing: Holds = { password: false, passkey: false };
const passwordOnly: Holds = { password: true, passkey: false };
const passkeyOnly: Holds = { password: false, passkey: true };
const both: Holds = { password: true, passkey: true };
const signIn = { purpose: "login" } as const;
const signUp = { purpose: "register" } as const;

describe("asksForHeldPassword", () => {
  it("tells a password a sign-in checks from one a sign-up chooses", () => {
    expect(asksForHeldPassword(currentPassword, "login")).toBe(true);
    expect(asksForHeldPassword(newPassword, "login")).toBe(false);
    expect(asksForHeldPassword(newPassword, "register")).toBe(false);
    expect(asksForHeldPassword(email, "login")).toBe(false);
  });

  it("goes by the purpose when the server sends no autofill token", () => {
    const bare: AskedField = { name: "x-auth-methods#password", type: "password" };
    expect(asksForHeldPassword(bare, "login")).toBe(true);
    expect(asksForHeldPassword(bare, "register")).toBe(false);
  });
});

describe("chooseAction", () => {
  const identifier = step("identifier", [email], [submit, passkey, register]);
  const password = step("password", [currentPassword], [submit]);
  const secondFactor = step("passkey", [], [passkey, createPasskey, skip]);

  it("types the identifier and the password when the person has one", () => {
    expect(chooseAction(identifier, passwordOnly, signIn)).toEqual({ action: "submit" });
    expect(chooseAction(password, passwordOnly, signIn)).toEqual({ action: "submit" });
    // With both, the password route first: the passkey comes on its own step.
    expect(chooseAction(identifier, both, signIn)).toEqual({ action: "submit" });
  });

  it("takes the passkey wherever a step offers it when that is all the person has", () => {
    expect(chooseAction(identifier, passkeyOnly, signIn)).toEqual({ action: "passkey" });
    const offersBoth = step("password", [currentPassword], [submit, passkey]);
    expect(chooseAction(offersBoth, passkeyOnly, signIn)).toEqual({ action: "passkey" });
  });

  it("never types a password the person does not have", () => {
    const choice = chooseAction(password, passkeyOnly, signIn);
    expect(choice).toEqual({
      stuck:
        'step "password": it asks for a password, which this person does not have (actions submit:submit)',
    });
  });

  it("chooses a password where the step is for choosing one", () => {
    const choose = step("register-password", [newPassword], [submit]);
    expect(chooseAction(choose, nothing, signUp)).toEqual({ action: "submit" });
  });

  it("uses a passkey on a passkey step, creates one without, and skips only when that is all there is", () => {
    expect(chooseAction(secondFactor, both, signIn)).toEqual({ action: "passkey" });
    expect(chooseAction(secondFactor, passwordOnly, signIn)).toEqual({
      action: "passkey_register",
    });
    const useOnly = step("passkey", [], [passkey, skip]);
    expect(chooseAction(useOnly, passwordOnly, signIn)).toEqual({ action: "skip" });
  });

  it("takes the skip link first when it is out to dodge the second factor", () => {
    expect(chooseAction(secondFactor, passwordOnly, { ...signIn, skipSecondFactor: true })).toEqual(
      { action: "skip", skips: true },
    );
  });

  it("takes a link that stays in the flow when nothing else is open, and never one that leaves it", () => {
    const passkeyFirst = step("passkey-first", [], [passkey, emailFallback, register]);
    expect(chooseAction(passkeyFirst, both, signIn)).toEqual({ action: "passkey" });
    expect(chooseAction(passkeyFirst, passwordOnly, signIn)).toEqual({
      action: "email_fallback",
      detour: true,
    });
    // The same link is not taken twice: that would be a loop.
    const taken = new Set(["passkey-first:email_fallback"]);
    expect(chooseAction(passkeyFirst, passwordOnly, signIn, taken)).toEqual({
      stuck:
        'step "passkey-first": it asks for a passkey, which this person does not have and the step offers no way to create (actions passkey:passkey, email_fallback:navigate, register:navigate)',
    });
  });

  it("says a step offers nothing when it asks for nothing the person lacks", () => {
    const dead = step("dead-end", [], [register]);
    expect(chooseAction(dead, passwordOnly, signIn)).toEqual({
      stuck: 'step "dead-end" offers nothing this person can do (actions register:navigate)',
    });
  });
});

describe("lacking", () => {
  it("names the password a sign-in step checks and the person does not have", () => {
    const password = step("password", [currentPassword], [submit]);
    expect(lacking(password, passkeyOnly, "login")).toEqual(["password"]);
    expect(lacking(password, passwordOnly, "login")).toEqual([]);
  });

  it("names the passkey only on a step that takes nothing else", () => {
    const useOnly = step("passkey", [], [passkey, skip]);
    expect(lacking(useOnly, passwordOnly, "login")).toEqual(["passkey"]);
    expect(lacking(useOnly, both, "login")).toEqual([]);
    // A step that also takes the identifier only offers the passkey.
    const identifier = step("identifier", [email], [submit, passkey]);
    expect(lacking(identifier, passwordOnly, "login")).toEqual([]);
  });
});

describe("Person", () => {
  it("holds a password once given one or once a step had them choose it", () => {
    const given = new Person("given", "http://localhost:3000");
    expect(given.holds()).toEqual({ password: false, passkey: false });
    const password = given.givePassword(15);
    expect(password.length).toBeGreaterThanOrEqual(15);
    expect(given.holds()).toEqual({ password: true, passkey: false });
    // A step that asks later gets the one they were given.
    expect(given.valueFor(currentPassword)).toBe(password);

    const chooses = new Person("chooses", "http://localhost:3000");
    chooses.valueFor(newPassword);
    expect(chooses.holds().password).toBe(true);
  });

  it("holds a passkey once its authenticator made one", () => {
    const person = new Person("passkey", "http://localhost:3000");
    person.authenticator.create({
      publicKey: { challenge: "c", rp: { id: "localhost" }, user: { id: "dXNlcg" } },
    });
    expect(person.holds()).toEqual({ password: false, passkey: true });
  });
});

describe("FlowDriver", () => {
  it("rotates and clears _zflow_ cookies regardless of Set-Cookie header order", () => {
    const driver = new FlowDriver({
      baseUrl: "http://localhost:8080",
      projectId: "proj_1",
      projectSecret: "sec_1",
      origin: "http://localhost:3000",
    });
    const responseWith = (...cookies: string[]) =>
      new Response("{}", { headers: cookies.map((cookie) => ["set-cookie", cookie]) });

    driver.absorb(responseWith("_zflow_a=1; Path=/", "_zflow_b=2; Path=/", "_zflow_a=; Max-Age=0"));
    driver.absorb(responseWith("_zflow_b=; Max-Age=0"));
    expect(driver.cookieHeader()).toBe("");
  });
});
