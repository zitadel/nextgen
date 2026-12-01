"use client";

import { type ReactNode, useState } from "react";
import { CopyButton } from "./copy-button";
import {
  type BrandChoice,
  brandStylesheet,
  COLORS,
  CORNERS,
  type Corners,
  DEFAULT_CHOICE,
  HEADINGS,
  type Headings,
} from "./showcase/brand-tokens";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import { login } from "./showcase/sessions";
import { SEGMENTS, segment, WINDOW_INSET, Window } from "./window";

/**
 * One row of the controls: its name in a column of its own (4.5rem, the same
 * in every row), then its options, in a segmented track when `segmented`.
 */
function Control({
  label,
  segmented = false,
  children,
}: {
  label: string;
  segmented?: boolean;
  children: ReactNode;
}) {
  return (
    <fieldset className="grid grid-cols-[4.5rem_minmax(0,1fr)] items-center gap-x-4">
      {/* A rendered legend would not take its place in the grid. */}
      <legend className="sr-only">{label}</legend>
      <span
        aria-hidden="true"
        className="font-mono text-[0.6875rem] text-text-muted uppercase leading-4 tracking-[0.08em]"
      >
        {label}
      </span>
      <div className={segmented ? `${SEGMENTS} w-fit` : "flex flex-wrap items-center gap-1.5"}>
        {children}
      </div>
    </fieldset>
  );
}

/** The three choices: a brand color (presets or any color), the corners, the heading face. */
export function BrandControls({
  choice,
  change,
  bare = false,
}: {
  choice: BrandChoice;
  change: (part: Partial<BrandChoice>) => void;
  /** Plain on the ground around it, without a window's inset and rule. */
  bare?: boolean;
}) {
  const custom = !COLORS.some(({ value }) => value === choice.color);
  return (
    <div
      className={
        bare
          ? "flex flex-col gap-2.5"
          : `flex flex-col gap-2.5 border-window-border border-b py-3.5 ${WINDOW_INSET}`
      }
    >
      <Control label="Color">
        {COLORS.map(({ name, value }) => (
          <button
            key={value}
            type="button"
            aria-label={name}
            aria-pressed={choice.color === value}
            title={name}
            onClick={() => change({ color: value })}
            className={`size-6 cursor-pointer rounded-full border-2 transition-transform ${
              choice.color === value
                ? "scale-110 border-text-primary"
                : "border-transparent hover:scale-105"
            }`}
            style={{ background: value }}
          />
        ))}
        <label
          title="Any color"
          className={`relative flex size-6 cursor-pointer items-center justify-center rounded-full border text-text-secondary text-xs leading-none has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-text-primary has-[:focus-visible]:outline-offset-2 hover:text-text-primary ${
            custom ? "border-text-primary border-solid" : "border-tint/20 border-dashed"
          }`}
          style={custom ? { background: choice.color } : undefined}
        >
          {custom ? "" : "+"}
          <input
            type="color"
            value={choice.color}
            onChange={(event) => change({ color: event.target.value })}
            aria-label="Any brand color"
            className="absolute inset-0 size-full cursor-pointer opacity-0"
          />
        </label>
      </Control>

      <Control label="Corners" segmented>
        {(Object.keys(CORNERS) as Corners[]).map((corners) => (
          <button
            key={corners}
            type="button"
            aria-pressed={choice.corners === corners}
            onClick={() => change({ corners })}
            className={segment(choice.corners === corners)}
          >
            {CORNERS[corners].label}
          </button>
        ))}
      </Control>

      <Control label="Heading" segmented>
        {(Object.keys(HEADINGS) as Headings[]).map((headings) => (
          <button
            key={headings}
            type="button"
            aria-pressed={choice.headings === headings}
            onClick={() => change({ headings })}
            className={segment(choice.headings === headings)}
            style={{ fontFamily: HEADINGS[headings].painted ?? HEADINGS[headings].css }}
          >
            {HEADINGS[headings].label}
          </button>
        ))}
      </Control>
    </div>
  );
}

/**
 * Embedded login's picture, live (zitadel/new-website's BrandPlayground):
 * the visitor picks a brand color, the corners and a heading face; the
 * stylesheet's rule rewrites itself, and the login under it, built from the
 * product's own atoms (login-preview.tsx), takes the look. Before shows it
 * without the stylesheet. `reserve` as LoginPreview's.
 */
export function BrandFrame({ reserve }: { reserve: string }) {
  const [choice, setChoice] = useState<BrandChoice>(DEFAULT_CHOICE);
  const [showResult, setShowResult] = useState(true);
  const [screen, setScreen] = useState(0);
  const change = (part: Partial<BrandChoice>) => {
    setChoice((current) => ({ ...current, ...part }));
    setShowResult(true);
  };
  const stylesheet = brandStylesheet(choice);
  return (
    <div className="flex flex-col gap-4">
      <Window title="app/globals.css" end={<CopyButton text={stylesheet} label="the stylesheet" />}>
        <BrandControls choice={choice} change={change} />
        <pre
          className={`overflow-x-auto py-4 font-mono text-(--zl-shiki-foreground) text-xs leading-5 ${WINDOW_INSET}`}
        >
          <code>{stylesheet}</code>
        </pre>
      </Window>
      <BrowserFrame url={login.url} showResult={showResult} onToggle={setShowResult}>
        <LoginPreview
          screens={login.screens}
          index={screen}
          onAdvance={() => setScreen((current) => (current + 1) % login.screens.length)}
          choice={showResult ? choice : undefined}
          reserve={reserve}
        />
      </BrowserFrame>
    </div>
  );
}
