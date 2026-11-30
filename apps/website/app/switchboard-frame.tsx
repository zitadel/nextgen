"use client";

import { useId, useState } from "react";
import { CommandWords, OutputLine } from "./command-line";
import { PlannedTag } from "./sections";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { type Flip, switchboardRuns } from "./showcase/runs";
import { ENTRY_SCREENS, login, type MethodSet } from "./showcase/sessions";
import { WINDOW_INSET, Window } from "./window";

type Method = "passkey" | "password" | "google";
type Methods = Record<Method, boolean>;

// The switches, in the order the schema lists them, each as the schema
// names it under `x-auth-methods` (Google is an `sso` provider there).
const METHODS: readonly { method: Method; label: string }[] = [
  { method: "passkey", label: "Passkey" },
  { method: "password", label: "Password" },
  { method: "google", label: "Google" },
];

// The ways to sign in the roadmap plans (choose-version/features.ts), by its
// names: shown, greyed, never switchable.
const PLANNED = [
  "Authenticator app (TOTP)",
  "One-time codes by email or SMS",
  "Security keys (U2F)",
];

// Every set of methods the recorded run deployed, in one order, so the
// login's stack holds each set's first screen (sessions.ts' ENTRY_SCREENS).
const SETS: readonly MethodSet[] = ["PW", "PWG", "P", "PG", "G", "W", "WG"];
const SCREENS = SETS.map((set) => ENTRY_SCREENS[set]);

function setOf({ passkey, password, google }: Methods): MethodSet {
  return `${passkey ? "P" : ""}${password ? "W" : ""}${google ? "G" : ""}` as MethodSet;
}

/** A method's switch: a real checkbox drawn as a switch, its label beside it. */
function Switch({ label, on, onChange }: { label: string; on: boolean; onChange: () => void }) {
  const id = useId();
  return (
    <div className={`flex items-center justify-between gap-4 py-3 ${WINDOW_INSET}`}>
      <label htmlFor={id} className="cursor-pointer text-sm text-text-primary leading-5">
        {label}
      </label>
      <span className="relative inline-flex">
        <input
          id={id}
          type="checkbox"
          role="switch"
          aria-checked={on}
          checked={on}
          onChange={onChange}
          className="peer absolute inset-0 size-full cursor-pointer opacity-0"
        />
        <span
          aria-hidden="true"
          className="flex h-5 w-9 items-center rounded-full bg-tint/20 p-0.5 transition-colors peer-checked:bg-text-primary peer-focus-visible:outline-2 peer-focus-visible:outline-text-primary peer-focus-visible:outline-offset-2 motion-reduce:transition-none"
        >
          <span
            className={`size-4 rounded-full bg-background shadow-sm transition-transform motion-reduce:transition-none ${on ? "translate-x-4" : ""}`}
          />
        </span>
      </span>
    </div>
  );
}

/**
 * Sign-in methods' picture, the switchboard: on the left the user schema's
 * sign-in methods for `human-user` as switches, the roadmap's greyed under
 * them, and under those the command your agent ran for the last flip with
 * its last line; on the right the login's first screen for the methods that
 * are on, live from its atoms. Every set the switches reach was deployed in
 * the recorded run (showcase/runs.ts). Switching off the only method left
 * keeps it on and shows the CLI's own refusal. It opens, server-rendered,
 * on passkey and password: passkey first.
 */
export function SwitchboardFrame() {
  const [methods, setMethods] = useState<Methods>({
    passkey: true,
    password: true,
    google: false,
  });
  const [flip, setFlip] = useState<Flip>("setup");
  const on = Object.values(methods).filter(Boolean).length;

  const toggle = (method: Method) => {
    if (methods[method] && on === 1) {
      setFlip(`${method}Guard` as Flip);
      return;
    }
    setMethods((current) => ({ ...current, [method]: !current[method] }));
    setFlip(`${method}${methods[method] ? "Off" : "On"}` as Flip);
  };

  const run = switchboardRuns[flip];
  const refused = flip.endsWith("Guard");

  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)]">
      <Window
        title={
          <span className="truncate">
            x-auth-methods <span className="text-text-muted">·</span> human-user
          </span>
        }
      >
        <fieldset className="divide-y divide-window-border">
          <legend className="sr-only">Sign-in methods of human-user</legend>
          {METHODS.map(({ method, label }) => (
            <Switch
              key={method}
              label={label}
              on={methods[method]}
              onChange={() => toggle(method)}
            />
          ))}
        </fieldset>
        <ul aria-label="Planned" className="border-window-border border-t">
          {PLANNED.map((name) => (
            <li
              key={name}
              className={`flex items-center justify-between gap-4 py-2.5 text-sm text-text-muted leading-5 ${WINDOW_INSET}`}
            >
              {name}
              <PlannedTag />
            </li>
          ))}
        </ul>
        {/* What your agent ran for the last flip, as it ran it, and its last
            word: a refusal in the error's ink. Announced as it changes. */}
        <div
          aria-live="polite"
          className={`mt-auto border-window-border border-t bg-window-sunken py-3 font-mono text-[0.6875rem] leading-5 ${WINDOW_INSET}`}
        >
          <p className="text-text-primary">
            <span aria-hidden="true" className="select-none text-text-muted">
              ${" "}
            </span>
            <CommandWords command={run.command} />
          </p>
          {run.output.map((line) => (
            <p key={line} className={`mt-1 ${refused ? "text-diff-removed" : "text-text-muted"}`}>
              <OutputLine text={line} />
            </p>
          ))}
        </div>
      </Window>
      <div className="min-w-0">
        <BrowserFrame url={login.url} showResult>
          <LoginPreview screens={SCREENS} index={SETS.indexOf(setOf(methods))} reserve="27rem" />
        </BrowserFrame>
      </div>
    </div>
  );
}
