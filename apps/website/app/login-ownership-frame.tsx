"use client";

import { type KeyboardEvent, type ReactNode, useEffect, useId, useRef, useState } from "react";
import { BrandControls } from "./brand-frame";
import { CommandWords, OutputLine } from "./command-line";
import { deployCommand } from "./commands";
import { CONTROL } from "./playground";
import { type BrandChoice, brandStylesheet, DEFAULT_CHOICE } from "./showcase/brand-tokens";
import { BrowserFrame } from "./showcase/browser-frame";
import { LoginPreview } from "./showcase/login-preview";
import {
  type DrawnLine,
  diffLines,
  EJECTS,
  eventsBy,
  FLOWS,
  type FlowChoice,
  LANGS,
  type Lang,
  type Locales,
  loginPageLines,
  SIGN_IN_EVENTS,
  SIGN_UP_EVENTS,
  signInScreens,
  TEMPLATES,
  type Template,
  text,
} from "./showcase/login-ownership";
import { FLOW_RUNS } from "./showcase/ownership-recording";
import { prefersReducedMotion } from "./showcase/motion";
import { login } from "./showcase/sessions";
import { SEGMENTS, segment, WINDOW_INSET, Window } from "./window";

type Tab = "look" | "words" | "flow" | "eject";
const TABS: readonly { tab: Tab; name: string; line: string }[] = [
  { tab: "look", name: "Look", line: "Your stylesheet's tokens. No deploy." },
  { tab: "words", name: "Words", line: "The component's locales. No deploy." },
  { tab: "flow", name: "Flow", line: "The steps, in your repo. A deploy." },
  { tab: "eject", name: "Eject", line: "The whole template, in your repo. A deploy." },
];

// The Words tab's start: the docs' example (customize-copy.mdx).
const WORDS_START = { title: "Welcome back", forLang: "en" as Lang, visitor: "en" as Lang };

/** The made-up mark the recorded run served as its logo (tmp: public/mark.svg). */
function Mark() {
  return (
    <svg aria-label="A made-up brand mark" role="img" viewBox="0 0 48 48" width="48" height="48">
      <rect width="48" height="48" rx="12" fill="#f25543" />
      <path d="M14 33 24 13l10 20H14Z" fill="#ffffff" />
      <circle cx="24" cy="28" r="3.5" fill="#f25543" />
    </svg>
  );
}

/** Lines of a file, a diff's added ones green and removed ones struck through in red. */
function Lines({ lines }: { lines: readonly DrawnLine[] }) {
  return (
    <div className="relative py-3 font-mono text-[0.6875rem] leading-5">
      {lines.map((line, index) =>
        line.kind === "gap" ? (
          <p
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one recording
            key={index}
            aria-hidden="true"
            className={`text-text-muted ${WINDOW_INSET}`}
          >
            ⋯
          </p>
        ) : (
          <div
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one recording
            key={index}
            className={`grid grid-cols-[1.5ch_minmax(0,1fr)] gap-x-2 ${WINDOW_INSET} ${
              line.kind === "added"
                ? "bg-diff-added-surface text-diff-added"
                : line.kind === "removed"
                  ? "bg-diff-removed-surface text-diff-removed"
                  : "text-(--zl-shiki-foreground)"
            }`}
          >
            <span aria-hidden="true" className="select-none">
              {line.kind === "added" ? "+" : line.kind === "removed" ? "-" : " "}
            </span>
            <span className="whitespace-pre-wrap break-words">
              {line.kind !== "context" && (
                <span className="sr-only">{line.kind === "added" ? "Added: " : "Removed: "}</span>
              )}
              {/^\s*/.exec(line.text)?.[0]}
              <span className={line.kind === "removed" ? "line-through" : ""}>
                {line.text.trimStart()}
              </span>
            </span>
          </div>
        ),
      )}
    </div>
  );
}

/** A command at its prompt and the lines it printed, on the window's sunken ground. */
function Ran({ command, output }: { command: string; output: readonly string[] }) {
  return (
    <div
      className={`border-window-border border-t bg-window-sunken py-3 font-mono text-[0.6875rem] leading-5 ${WINDOW_INSET}`}
    >
      <p className="text-text-primary">
        <span aria-hidden="true" className="select-none text-text-muted">
          ${" "}
        </span>
        <CommandWords command={command} />
      </p>
      {output.map((line) => (
        <p key={line} className="text-text-muted">
          <OutputLine text={line} />
        </p>
      ))}
    </div>
  );
}

/** A row of choices in a segmented track, real radio buttons under a label. */
function Choices<T extends string>({
  label,
  options,
  value,
  onChange,
  mono = false,
}: {
  label: string;
  options: readonly { value: T; name: string }[];
  value: T;
  onChange: (value: T) => void;
  mono?: boolean;
}) {
  const name = useId();
  return (
    <fieldset className={`flex flex-wrap items-center gap-x-3 gap-y-2 ${WINDOW_INSET} py-3`}>
      <legend className="sr-only">{label}</legend>
      <span
        aria-hidden="true"
        className="font-mono text-[0.6875rem] text-text-muted uppercase tracking-[0.08em]"
      >
        {label}
      </span>
      <div className={`${SEGMENTS} w-fit`}>
        {options.map((option) => (
          <label
            key={option.value}
            className={`${segment(option.value === value)} cursor-pointer has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-text-primary ${mono ? "font-mono" : ""}`}
          >
            <input
              type="radio"
              name={name}
              value={option.value}
              checked={option.value === value}
              onChange={() => onChange(option.value)}
              className="sr-only"
            />
            {option.name}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

/**
 * Embedded login's picture: one login, live from the product's atoms, under
 * four tabs that own more of it each, from the look to the whole template,
 * each with its controls and the lines of the file it changes; beside it,
 * what Zitadel's server did for a recorded sign-in through setup's flow,
 * which no tab changes. Each tab starts from setup's login, and leaves it
 * so when the visitor moves on. Walking setup's flow ticks the server's
 * rows in as the recorded sign-in made them; it opens, server-rendered, on
 * the Look tab with every row in, and with reduced motion they stay in.
 * On a phone: the tabs and the login, then the file, then the server.
 */
export function LoginOwnershipFrame({ still = false }: { still?: boolean }) {
  const [tab, setTab] = useState<Tab>("look");
  const [choice, setChoice] = useState<BrandChoice>(DEFAULT_CHOICE);
  const [words, setWords] = useState(WORDS_START);
  const [flow, setFlow] = useState<FlowChoice>("password-first");
  const [template, setTemplate] = useState<Template>("built-in");
  const [screen, setScreen] = useState(0);
  const [live, setLive] = useState(false);
  const tabs = useRef<(HTMLButtonElement | null)[]>([]);
  const id = useId();

  useEffect(() => {
    if (!still && !prefersReducedMotion()) setLive(true);
  }, [still]);

  const choose = (next: Tab) => {
    setTab(next);
    setChoice(DEFAULT_CHOICE);
    setWords(WORDS_START);
    setFlow("password-first");
    setTemplate("built-in");
    setScreen(0);
  };
  const onTabKey = (event: KeyboardEvent) => {
    const at = TABS.findIndex((each) => each.tab === tab);
    const step = event.key === "ArrowRight" ? 1 : event.key === "ArrowLeft" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    const next = (at + step + TABS.length) % TABS.length;
    choose(TABS[next]?.tab ?? "look");
    tabs.current[next]?.focus();
  };

  const locales: Locales = { [words.forLang]: { "identifier.title": words.title } };
  const screens =
    tab === "words"
      ? signInScreens("password-first", words.visitor, locales)
      : signInScreens(tab === "flow" ? flow : "password-first", "en");
  const walksSetupFlow = tab !== "flow" || flow === "password-first";
  const shown = live && walksSetupFlow ? eventsBy(screen) : SIGN_IN_EVENTS.length;

  const files: Record<Tab, ReactNode> = {
    look: (
      <Window title="app/globals.css">
        <BrandControls
          choice={choice}
          change={(part) => setChoice((now) => ({ ...now, ...part }))}
        />
        <pre
          className={`overflow-x-auto py-3 font-mono text-(--zl-shiki-foreground) text-[0.6875rem] leading-5 ${WINDOW_INSET}`}
        >
          <code>{brandStylesheet(choice)}</code>
        </pre>
      </Window>
    ),
    words: (
      <Window title="app/login/page.tsx">
        <div
          className={`flex flex-col gap-2.5 border-window-border border-b py-3.5 ${WINDOW_INSET}`}
        >
          <label className="flex flex-col gap-1 text-text-muted text-xs">
            identifier.title
            <input
              type="text"
              value={words.title}
              maxLength={40}
              onChange={(event) => setWords((now) => ({ ...now, title: event.target.value }))}
              className={CONTROL}
            />
          </label>
          <div className="grid grid-cols-2 gap-3">
            <label className="flex flex-col gap-1 text-text-muted text-xs">
              Set for
              <select
                value={words.forLang}
                onChange={(event) =>
                  setWords((now) => ({ ...now, forLang: event.target.value as Lang }))
                }
                className={CONTROL}
              >
                {LANGS.map(({ lang, name }) => (
                  <option key={lang} value={lang}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex flex-col gap-1 text-text-muted text-xs">
              Visitor's language
              <select
                value={words.visitor}
                onChange={(event) =>
                  setWords((now) => ({ ...now, visitor: event.target.value as Lang }))
                }
                className={CONTROL}
              >
                {LANGS.map(({ lang, name }) => (
                  <option key={lang} value={lang}>
                    {name}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>
        <Lines lines={loginPageLines(locales)} />
        <p
          className={`border-window-border border-t py-3 text-text-muted text-xs leading-5 ${WINDOW_INSET}`}
        >
          The title shows “{text("identifier.title", words.visitor, locales)}”: a built-in
          translation for the visitor's language wins over your English.
        </p>
      </Window>
    ),
    flow: (
      <Window title=".zitadel/flows/default-login.json">
        <Choices
          label="Sign-in"
          options={FLOWS.map(({ flow: value, name }) => ({ value, name }))}
          value={flow}
          onChange={(value) => {
            setFlow(value);
            setScreen(0);
          }}
        />
        <section
          // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region takes focus so the keyboard can scroll it
          tabIndex={0}
          aria-label="The flow file's change"
          className="max-h-64 overflow-y-auto border-window-border border-t focus-visible:outline-2 focus-visible:outline-text-primary"
        >
          {FLOW_RUNS[flow].diff ? (
            <Lines lines={diffLines(FLOW_RUNS[flow].diff)} />
          ) : (
            <p className={`py-3 font-mono text-[0.6875rem] text-text-muted ${WINDOW_INSET}`}>
              As setup wrote it.
            </p>
          )}
        </section>
        <Ran command={deployCommand} output={[FLOW_RUNS[flow].release]} />
      </Window>
    ),
    eject: (
      <Window title=".zitadel/branding/">
        <Choices
          label="Template"
          options={TEMPLATES.map(({ template: value, name }) => ({ value, name }))}
          value={template}
          onChange={setTemplate}
          mono
        />
        {template === "built-in" ? (
          <p
            className={`border-window-border border-t py-3 text-text-muted text-xs leading-5 ${WINDOW_INSET}`}
          >
            No files: the login runs on the template Zitadel maintains.
          </p>
        ) : (
          <section
            // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region takes focus so the keyboard can scroll it
            tabIndex={0}
            aria-label="What the eject wrote"
            className="relative max-h-64 overflow-y-auto focus-visible:outline-2 focus-visible:outline-text-primary"
          >
            <Ran command={EJECTS[template].command} output={EJECTS[template].output} />
            <div className="border-window-border border-t">
              <p className={`pt-3 font-mono text-[0.6875rem] text-text-muted ${WINDOW_INSET}`}>
                branding.json
              </p>
              <Lines
                lines={EJECTS[template].branding
                  .split("\n")
                  .map((line) => ({ kind: "context", text: line }))}
              />
            </div>
            <Ran command={deployCommand} output={[EJECTS[template].release]} />
          </section>
        )}
        <p
          className={`border-window-border border-t py-3 text-text-muted text-xs leading-5 ${WINDOW_INSET}`}
        >
          The template can't carry scripts, and its {"{% mandatory_gates %}"} tag keeps a required
          field and the main button on every step.
        </p>
      </Window>
    ),
  };

  const server = (
    <Window title="Zitadel's server">
      <p
        className={`border-window-border border-b py-3 text-text-muted text-xs leading-5 ${WINDOW_INSET}`}
      >
        A recorded sign-in through setup's flow, from its events.
      </p>
      <ol className="divide-y divide-window-border">
        {SIGN_IN_EVENTS.map((event, index) => {
          const done = index < shown;
          return (
            <li
              key={`${event.type}-${event.check ?? ""}`}
              className={`grid grid-cols-[1rem_minmax(0,1fr)] gap-x-2.5 py-2.5 transition-opacity duration-300 motion-reduce:transition-none ${WINDOW_INSET} ${done ? "" : "opacity-35"}`}
            >
              <span
                aria-hidden="true"
                className={`mt-0.5 text-xs leading-4 ${done ? "text-success" : "text-text-muted"}`}
              >
                {done ? "✓" : "·"}
              </span>
              <span className="flex min-w-0 flex-col">
                <span className="break-words font-mono text-[0.6875rem] text-text-primary leading-5">
                  {event.type}
                  {event.check && <span className="text-text-muted"> {event.check}</span>}
                </span>
                <span className="text-text-secondary text-xs leading-5">{event.caption}</span>
                {!done && <span className="sr-only">Not yet.</span>}
              </span>
            </li>
          );
        })}
      </ol>
      <p
        className={`border-window-border border-t pt-3 font-mono text-[0.6875rem] text-text-muted ${WINDOW_INSET}`}
      >
        A sign-up adds
      </p>
      <ul className="pb-2">
        {SIGN_UP_EVENTS.map((event) => (
          <li key={event.type} className={`flex flex-col py-1.5 ${WINDOW_INSET}`}>
            <span className="break-words font-mono text-[0.6875rem] text-text-primary leading-5">
              {event.type}
            </span>
            <span className="text-text-secondary text-xs leading-5">{event.caption}</span>
          </li>
        ))}
      </ul>
    </Window>
  );

  const preview = (
    <BrowserFrame url={login.url} showResult>
      <LoginPreview
        screens={screens}
        index={Math.min(screen, screens.length - 1)}
        onAdvance={() => setScreen((now) => (now + 1) % screens.length)}
        choice={tab === "look" ? choice : undefined}
        design={tab === "eject" && template === "minimal" ? "minimal" : undefined}
        logo={tab === "eject" && template === "centered" ? <Mark /> : undefined}
        reserve="31rem"
      />
    </BrowserFrame>
  );

  if (still) {
    return (
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)] sm:items-start">
        {preview}
        {server}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-3">
        <p className="font-mono text-text-muted text-xs leading-4">Your app</p>
        <div
          role="tablist"
          aria-label="What you own"
          className={`${SEGMENTS} w-fit`}
          onKeyDown={onTabKey}
        >
          {TABS.map((each, index) => (
            <button
              key={each.tab}
              ref={(element) => {
                tabs.current[index] = element;
              }}
              type="button"
              role="tab"
              id={`${id}-tab-${each.tab}`}
              aria-selected={each.tab === tab}
              aria-controls={`${id}-panel`}
              tabIndex={each.tab === tab ? 0 : -1}
              onClick={() => choose(each.tab)}
              className={segment(each.tab === tab)}
            >
              {index + 1}. {each.name}
            </button>
          ))}
        </div>
        <p className="text-text-secondary text-sm leading-6">
          {TABS.find((each) => each.tab === tab)?.line}
        </p>
      </div>
      <div
        role="tabpanel"
        id={`${id}-panel`}
        aria-labelledby={`${id}-tab-${tab}`}
        className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_minmax(0,0.85fr)] lg:items-start"
      >
        <div className="min-w-0 lg:order-2">{preview}</div>
        <div className="min-h-[29.5rem] min-w-0 lg:order-1">{files[tab]}</div>
        <div className="min-w-0 lg:order-3">
          <p className="mb-3 font-mono text-text-muted text-xs leading-4 lg:hidden">
            Zitadel's server
          </p>
          {server}
        </div>
      </div>
      <p className="text-pretty text-text-muted text-xs leading-5">
        Each tab starts from setup's login, and leaves it so when you move on. Every flow and design
        here was deployed in a recorded run with CLI 0.10.0; the words follow the dictionaries the
        component ships.
      </p>
    </div>
  );
}
