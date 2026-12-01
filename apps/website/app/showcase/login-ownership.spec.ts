import { describe, expect, it } from "vitest";

import {
  diffLines,
  eventsBy,
  loginPageLines,
  SIGN_IN_EVENTS,
  signInScreens,
  text,
} from "./login-ownership";
import { FLOW_RUNS } from "./ownership-recording";
import { login } from "./sessions";

describe("text", () => {
  // The lookup customize-copy.mdx states, in its own examples.
  it("shows your text for the language you set it in", () => {
    expect(text("identifier.title", "en", { en: { "identifier.title": "Welcome back" } })).toBe(
      "Welcome back",
    );
  });

  it("keeps the built-in translation over your English", () => {
    expect(text("identifier.title", "de", { en: { "identifier.title": "Welcome back" } })).toBe(
      "Anmelden",
    );
  });

  it("takes your entry for the visitor's language first", () => {
    expect(text("identifier.title", "it", { it: { "identifier.title": "Bentornato" } })).toBe(
      "Bentornato",
    );
  });

  it("ignores your entry for another language", () => {
    expect(text("identifier.title", "en", { de: { "identifier.title": "Willkommen" } })).toBe(
      "Sign in",
    );
  });
});

describe("signInScreens", () => {
  it("draws setup's flow as the site's recorded login does", () => {
    expect(signInScreens("password-first", "en")).toEqual(login.screens);
  });

  it("walks the passkey-first preset by its way to the email", () => {
    const screens = signInScreens("passkey-first", "en");
    expect(screens.map((screen) => screen.title)).toEqual([
      "Sign in",
      "Sign in",
      "Sign in",
      "You're signed in",
    ]);
    expect(screens[0]).toMatchObject({
      action: "Continue with passkey",
      secondary: "Sign in another way",
      advanceOn: "secondary",
    });
  });

  it("asks for the email and the password on one screen", () => {
    const [first] = signInScreens("one-screen", "en");
    expect(first?.fields.map((field) => field.label)).toEqual(["Email", "Password"]);
  });

  it("speaks German from the shipped dictionary", () => {
    expect(signInScreens("password-first", "de")[0]?.action).toBe("Weiter");
  });
});

describe("eventsBy", () => {
  it("ticks the server's rows in as the recorded sign-in made them", () => {
    expect(eventsBy(0)).toBe(1);
    expect(eventsBy(1)).toBe(2);
    expect(eventsBy(2)).toBe(SIGN_IN_EVENTS.length);
  });
});

describe("the recorded flows", () => {
  it("cut the one-screen change to its two hunks", () => {
    const lines = diffLines(FLOW_RUNS["one-screen"].diff);
    expect(lines.filter((line) => line.kind === "gap")).toHaveLength(1);
    expect(lines.filter((line) => line.kind === "added").map((line) => line.text.trim())).toEqual([
      '"email",',
      '"x-auth-methods#password"',
      '"target": "done"',
    ]);
  });

  it("leave setup's flow as setup wrote it", () => {
    expect(FLOW_RUNS["password-first"].diff).toBe("");
  });
});

it("writes the locales into the login page", () => {
  const added = loginPageLines({ en: { "identifier.title": "Welcome back" } }).find(
    (line) => line.kind === "added",
  );
  // As customize-copy.mdx writes it.
  expect(added?.text).toBe('  locales={{ en: { "identifier.title": "Welcome back" } }}');
});
