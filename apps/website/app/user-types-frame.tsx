"use client";

import { type KeyboardEvent, useId, useRef, useState } from "react";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { USER_TYPES } from "./showcase/user-types";
import { SEGMENTS, segment, WINDOW_INSET, Window } from "./window";

const TAG = "rounded border border-border-primary px-1.5 text-[0.625rem] text-text-muted leading-4";

/**
 * User management's second picture: the run's user types as tabs, each its
 * fields with their marks, how its users sign in, and its own sign-up, live
 * from the login's atoms. The tabs are a real tab list: the arrow keys move
 * between them. It opens, server-rendered, on setup's type.
 */
export function UserTypesFrame() {
  const [chosen, setChosen] = useState(0);
  const id = useId();
  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const type = USER_TYPES[chosen] ?? (USER_TYPES[0] as (typeof USER_TYPES)[number]);

  const onKey = (event: KeyboardEvent) => {
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = (chosen + step + USER_TYPES.length) % USER_TYPES.length;
    setChosen(next);
    tabs.current[next]?.focus();
  };

  return (
    <div className="flex flex-col gap-4">
      <div role="tablist" aria-label="User types" className={`${SEGMENTS} w-fit`} onKeyDown={onKey}>
        {USER_TYPES.map((each, index) => (
          <button
            key={each.objectType}
            ref={(element) => {
              tabs.current[index] = element;
            }}
            type="button"
            role="tab"
            id={`${id}-tab-${index}`}
            aria-selected={index === chosen}
            aria-controls={`${id}-panel`}
            tabIndex={index === chosen ? 0 : -1}
            onClick={() => setChosen(index)}
            className={`${segment(index === chosen)} font-mono`}
          >
            {each.objectType}
          </button>
        ))}
      </div>
      <div
        role="tabpanel"
        id={`${id}-panel`}
        aria-labelledby={`${id}-tab-${chosen}`}
        className="grid gap-4 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] md:items-start"
      >
        <Window title={type.file}>
          <p
            className={`border-window-border border-b py-3 text-text-secondary text-xs leading-5 ${WINDOW_INSET}`}
          >
            {type.description}
          </p>
          <ul aria-label="Fields" className="divide-y divide-window-border">
            {type.fields.map((field) => (
              <li
                key={field.name}
                className={`flex flex-wrap items-center gap-2 py-2.5 ${WINDOW_INSET}`}
              >
                <span className="mr-auto font-mono text-text-primary text-xs leading-5">
                  {field.name}
                </span>
                {field.format && <span className={TAG}>{field.format}</span>}
                {field.required && <span className={TAG}>required</span>}
                {field.unique && <span className={TAG}>unique</span>}
                {field.identifier && <span className={TAG}>identifier</span>}
              </li>
            ))}
          </ul>
          <div
            className={`flex flex-wrap items-center gap-2 border-window-border border-t py-3 ${WINDOW_INSET}`}
          >
            <span className="mr-1 text-text-muted text-xs leading-5">Signs in with</span>
            {type.methods.map((method) => (
              <span
                key={method}
                className="rounded-md bg-tint/10 px-2 py-0.5 text-text-primary text-xs leading-5"
              >
                {method}
              </span>
            ))}
          </div>
        </Window>
        <BrowserFrame url="localhost:3000/register" showResult>
          <LoginPreview
            screens={USER_TYPES.map((each) => each.signUp)}
            index={chosen}
            reserve="22rem"
          />
        </BrowserFrame>
      </div>
    </div>
  );
}
