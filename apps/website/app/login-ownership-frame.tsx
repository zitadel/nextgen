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
import { prefersReducedMotion, useInView } from "./showcase/motion";
import { FLOW_RUNS } from "./showcase/ownership-recording";
import { login } from "./showcase/sessions";
import { SEGMENTS, segment, WINDOW_INSET, Window } from "./window";

type Level = "look" | "words" | "flow" | "eject";

/** The four levels, each owning more of the login: what you change, where it lives, and whether it deploys. */
const LEVELS: readonly {
  level: Level;
  name: string;
  line: ReactNode;
  deploys: boolean;
  file: string;
}[] = [
  {
    level: "look",
    name: "Look",
    line: (
      <>
        Colour, corners and type, from your stylesheet's{" "}
        <span className="whitespace-nowrap font-mono text-[0.8125rem]">--zl-*</span> tokens.
      </>
    ),
    deploys: false,
    file: "app/globals.css",
  },
  {
    level: "words",
    name: "Words",
    line: "Any text, in English, German or Italian, through the login's locales in your page.",
    deploys: false,
    file: "app/login/page.tsx",
  },
  {
    level: "flow",
    name: "Flow",
    line: "The steps and their order, in your repo's flow file.",
    deploys: true,
    file: ".zitadel/flows/default-login.json",
  },
  {
    level: "eject",
    name: "Eject",
    line: "The whole template, copied into your repo for you to change.",
    deploys: true,
    file: ".zitadel/branding/",
  },
];

// The Words level's start: the docs' example (customize-copy.mdx).
const WORDS_START = { title: "Welcome back", forLang: "en" as Lang, visitor: "en" as Lang };

// How far apart the server's steps tick in when section 02 comes into view.
const TICK = 350;

/** The made-up mark the recorded run served as its logo. */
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
    <div className="relative py-2 font-mono text-[0.6875rem] leading-5">
      {lines.map((line, index) =>
        line.kind === "gap" ? (
          <p
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one recording
            key={index}
            aria-hidden="true"
            className="px-4 text-text-muted"
          >
            ⋯
          </p>
        ) : (
          <div
            // biome-ignore lint/suspicious/noArrayIndexKey: the lines of one recording
            key={index}
            className={`grid grid-cols-[1.5ch_minmax(0,1fr)] gap-x-2 px-4 ${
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

/** A command at its prompt and the lines it printed. */
function Ran({
  command,
  output,
  className = "",
}: {
  command: string;
  output: readonly string[];
  className?: string;
}) {
  return (
    <div className={`font-mono text-[0.6875rem] leading-5 ${className}`}>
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

/** A row of choices in a segmented track: real radio buttons under a label. */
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
    <fieldset className="flex flex-wrap items-center gap-x-3 gap-y-2">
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

/** A section's header: its number in mono, its heading, one sentence. */
function SectionHeader({
  id,
  number,
  title,
  line,
}: {
  id: string;
  number: string;
  title: string;
  line: string;
}) {
  return (
    <header className="flex max-w-2xl flex-col gap-3">
      <p className="font-mono text-text-muted text-xs leading-4">{number}</p>
      <h2 id={id} className="text-balance font-heading text-2xl text-text-primary leading-8">
        {title}
      </h2>
      <p className="text-pretty text-text-secondary leading-7">{line}</p>
    </header>
  );
}

/** The server's steps for the still picture: a window of rows, as the front page shows them. */
function ServerWindow() {
  return (
    <Window title="Zitadel's server">
      <p
        className={`border-window-border border-b py-3 text-text-muted text-xs leading-5 ${WINDOW_INSET}`}
      >
        A recorded sign-in through setup's flow, from its events.
      </p>
      <ol className="divide-y divide-window-border">
        {SIGN_IN_EVENTS.map((event) => (
          <li
            key={`${event.type}-${event.check ?? ""}`}
            className={`grid grid-cols-[1rem_minmax(0,1fr)] gap-x-2.5 py-2.5 ${WINDOW_INSET}`}
          >
            <span aria-hidden="true" className="mt-0.5 text-success text-xs leading-4">
              ✓
            </span>
            <span className="flex min-w-0 flex-col">
              <span className="break-words font-mono text-[0.6875rem] text-text-primary leading-5">
                {event.type}
                {event.check && <span className="text-text-muted"> {event.check}</span>}
              </span>
              <span className="text-text-secondary text-xs leading-5">{event.caption}</span>
            </span>
          </li>
        ))}
      </ol>
    </Window>
  );
}

/**
 * The server's steps as a timeline: across, six equal columns on one line,
 * from a laptop up; down, with the line on the left, below. A step is lit
 * once it has happened.
 */
function Timeline({ lit }: { lit: number }) {
  return (
    <ol className="relative grid gap-y-5 lg:grid-cols-6 lg:gap-x-4">
      {/* The line: down the dots' column on a phone, across their row from a laptop up. */}
      <span
        aria-hidden="true"
        className="absolute top-2.5 bottom-2.5 left-[0.6875rem] w-px bg-border-primary lg:top-[0.6875rem] lg:right-[calc(100%/12)] lg:bottom-auto lg:left-[calc(100%/12)] lg:h-px lg:w-auto"
      />
      {SIGN_IN_EVENTS.map((event, index) => {
        const done = index < lit;
        return (
          <li
            key={`${event.type}-${event.check ?? ""}`}
            className="relative grid grid-cols-[1.375rem_minmax(0,1fr)] gap-x-3 lg:flex lg:flex-col lg:items-center lg:gap-3 lg:text-center"
          >
            <span
              aria-hidden="true"
              className={`flex size-[1.375rem] items-center justify-center rounded-full border text-[0.6875rem] transition-colors duration-300 motion-reduce:transition-none ${
                done
                  ? "border-success bg-background text-success"
                  : "border-border-primary bg-background text-transparent"
              }`}
            >
              ✓
            </span>
            <span
              className={`flex min-w-0 flex-col gap-0.5 transition-opacity duration-300 motion-reduce:transition-none ${done ? "" : "opacity-40"}`}
            >
              <span className="break-words font-mono text-[0.6875rem] text-text-primary leading-5">
                {event.type}
                {event.check && <span className="text-text-muted"> {event.check}</span>}
              </span>
              <span className="text-pretty text-sm text-text-secondary leading-5">
                {event.caption}
              </span>
              {!done && <span className="sr-only">Not yet.</span>}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

/**
 * Embedded login's two sections, which share their state: 01, the login you
 * own, at four levels from the look to the whole template, one open at a
 * time with its controls, beside the login, live from the product's atoms,
 * and under it the lines of the file the level changes; 02, what Zitadel's
 * server did for a recorded sign-in through setup's flow, as a timeline.
 * Each level starts from setup's login. The timeline opens, server-rendered,
 * all lit; in view, with motion allowed, its steps tick in once, and as the
 * visitor walks setup's flow in 01 they follow the screen. With reduced
 * motion they stay lit. With `still`, for the front page, the login beside
 * the server's steps, as it opens.
 */
export function LoginOwnershipFrame({ still = false }: { still?: boolean }) {
  const [level, setLevel] = useState<Level>("look");
  const [choice, setChoice] = useState<BrandChoice>(DEFAULT_CHOICE);
  const [words, setWords] = useState(WORDS_START);
  const [flow, setFlow] = useState<FlowChoice>("password-first");
  const [template, setTemplate] = useState<Template>("built-in");
  const [screen, setScreen] = useState(0);
  const [walked, setWalked] = useState(false);
  const [ticked, setTicked] = useState<number>(SIGN_IN_EVENTS.length);
  const played = useRef(false);
  const timers = useRef<ReturnType<typeof setTimeout>[]>([]);
  const timeline = useRef<HTMLDivElement>(null);
  const inView = useInView(timeline, 0.4);
  const rows = useRef<(HTMLButtonElement | null)[]>([]);
  const id = useId();

  // In view, with motion allowed: the steps tick in once, one after another.
  // Once started it runs to the end, whatever scrolls; it stops only when
  // the frame goes.
  useEffect(() => {
    if (still || played.current || walked || !inView || prefersReducedMotion()) return;
    played.current = true;
    setTicked(0);
    timers.current = SIGN_IN_EVENTS.map((_, index) =>
      setTimeout(() => setTicked(index + 1), TICK * (index + 1)),
    );
  }, [still, walked, inView]);
  useEffect(
    () => () => {
      for (const timer of timers.current) clearTimeout(timer);
    },
    [],
  );

  const choose = (next: Level) => {
    setLevel(next);
    setChoice(DEFAULT_CHOICE);
    setWords(WORDS_START);
    setFlow("password-first");
    setTemplate("built-in");
    setScreen(0);
  };
  const onRowKey = (event: KeyboardEvent) => {
    const at = rows.current.indexOf(document.activeElement as HTMLButtonElement);
    if (at < 0) return;
    const step = event.key === "ArrowDown" ? 1 : event.key === "ArrowUp" ? -1 : 0;
    if (!step) return;
    event.preventDefault();
    rows.current[(at + step + LEVELS.length) % LEVELS.length]?.focus();
  };

  const locales: Locales = { [words.forLang]: { "identifier.title": words.title } };
  const screens =
    level === "words"
      ? signInScreens("password-first", words.visitor, locales)
      : signInScreens(level === "flow" ? flow : "password-first", "en");
  const walksSetupFlow = level !== "flow" || flow === "password-first";
  const lit = walked ? (walksSetupFlow ? eventsBy(screen) : SIGN_IN_EVENTS.length) : ticked;

  const preview = (
    <BrowserFrame url={login.url} showResult>
      <LoginPreview
        screens={screens}
        index={Math.min(screen, screens.length - 1)}
        onAdvance={() => {
          setWalked(true);
          setScreen((now) => (now + 1) % screens.length);
        }}
        choice={level === "look" ? choice : undefined}
        design={level === "eject" && template === "minimal" ? "minimal" : undefined}
        logo={level === "eject" && template === "centered" ? <Mark /> : undefined}
        reserve="31rem"
      />
    </BrowserFrame>
  );

  if (still) {
    return (
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)] sm:items-start">
        {preview}
        <ServerWindow />
      </div>
    );
  }

  // Each level's controls, plain on its open row.
  const controls: Record<Level, ReactNode> = {
    look: (
      <BrandControls
        bare
        choice={choice}
        change={(part) => setChoice((now) => ({ ...now, ...part }))}
      />
    ),
    words: (
      <div className="flex flex-col gap-3">
        <label className="flex flex-col gap-1 text-text-muted text-xs">
          <span className="font-mono">identifier.title</span>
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
        <p className="text-pretty text-text-secondary text-xs leading-5">
          The title reads “{text("identifier.title", words.visitor, locales)}”: your text for the
          visitor's language first, then the built-in one, then your English.
        </p>
      </div>
    ),
    flow: (
      <Choices
        label="Sign-in"
        options={FLOWS.map(({ flow: value, name }) => ({ value, name }))}
        value={flow}
        onChange={(value) => {
          setFlow(value);
          setScreen(0);
        }}
      />
    ),
    eject: (
      <div className="flex flex-col gap-3">
        <Choices
          label="Template"
          options={TEMPLATES.map(({ template: value, name }) => ({ value, name }))}
          value={template}
          onChange={setTemplate}
          mono
        />
        <p className="text-pretty text-text-secondary text-xs leading-5">
          The template can't carry scripts, and its {"{% mandatory_gates %}"} tag keeps a required
          field and the main button on every step.
        </p>
      </div>
    ),
  };

  // The lines of the file the open level changes, and its deploy.
  const lines: Record<Level, ReactNode> = {
    look: (
      <pre className="px-4 py-2 font-mono text-(--zl-shiki-foreground) text-[0.6875rem] leading-5">
        <code>{brandStylesheet(choice)}</code>
      </pre>
    ),
    words: <Lines lines={loginPageLines(locales)} />,
    flow: FLOW_RUNS[flow].diff ? (
      <Lines lines={diffLines(FLOW_RUNS[flow].diff)} />
    ) : (
      <p className="px-4 py-2 font-mono text-[0.6875rem] text-text-muted leading-5">
        As setup wrote it.
      </p>
    ),
    eject:
      template === "built-in" ? (
        <p className="px-4 py-2 text-text-muted text-xs leading-5">
          No files: the login runs on the template Zitadel maintains.
        </p>
      ) : (
        <div className="flex flex-col gap-3 py-2">
          <Ran
            command={EJECTS[template].command}
            output={EJECTS[template].output}
            className="px-4"
          />
          <div>
            <p className="px-4 font-mono text-[0.6875rem] text-text-muted">branding.json</p>
            <Lines
              lines={EJECTS[template].branding
                .split("\n")
                .map((line) => ({ kind: "context", text: line }))}
            />
          </div>
        </div>
      ),
  };
  const release =
    level === "flow"
      ? FLOW_RUNS[flow].release
      : level === "eject" && template !== "built-in"
        ? EJECTS[template].release
        : undefined;
  const open = LEVELS.find((each) => each.level === level) ?? LEVELS[0];

  return (
    <>
      <section
        aria-labelledby={`${id}-own`}
        className="scroll-mt-20 overflow-x-clip px-6 pt-4 pb-12 md:pb-16"
      >
        <div className="mx-auto max-w-6xl">
          <SectionHeader
            id={`${id}-own`}
            number="01"
            title="You own the experience."
            line="Four levels, each owning more of the login. Stop at the one that gives you what you need."
          />
          <div className="mt-8 grid gap-8 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] lg:items-start lg:gap-10">
            <ol className="flex flex-col gap-2" onKeyDown={onRowKey}>
              {LEVELS.map((each, index) => {
                const isOpen = each.level === level;
                return (
                  <li
                    key={each.level}
                    className={`rounded-2xl border transition-colors motion-reduce:transition-none ${
                      isOpen
                        ? "border-text-muted/40 bg-tint/[0.05]"
                        : "border-transparent hover:bg-tint/[0.03]"
                    }`}
                  >
                    <button
                      ref={(element) => {
                        rows.current[index] = element;
                      }}
                      type="button"
                      id={`${id}-level-${each.level}`}
                      aria-expanded={isOpen}
                      aria-controls={`${id}-panel-${each.level}`}
                      onClick={() => choose(each.level)}
                      className="grid w-full cursor-pointer grid-cols-[2rem_minmax(0,1fr)_auto] items-baseline gap-x-3 rounded-2xl px-4 py-3.5 text-left focus-visible:outline-2 focus-visible:outline-text-primary"
                    >
                      <span className="font-mono text-text-muted text-xs">
                        {String(index + 1).padStart(2, "0")}
                      </span>
                      <span className="flex min-w-0 flex-col gap-0.5">
                        <span className="font-heading text-lg text-text-primary leading-7">
                          {each.name}
                        </span>
                        <span className="text-pretty text-sm text-text-secondary leading-6">
                          {each.line}
                        </span>
                      </span>
                      <span className="whitespace-nowrap rounded-full border border-border-primary px-2 py-0.5 text-[0.6875rem] text-text-muted leading-4">
                        {each.deploys ? "A deploy" : "No deploy"}
                      </span>
                    </button>
                    <section
                      id={`${id}-panel-${each.level}`}
                      aria-labelledby={`${id}-level-${each.level}`}
                      hidden={!isOpen}
                      className="px-4 pb-4 max-lg:min-h-[12.5rem] sm:pl-[3.75rem]"
                    >
                      {isOpen && controls[each.level]}
                    </section>
                  </li>
                );
              })}
            </ol>
            <div className="flex min-w-0 flex-col gap-3 lg:sticky lg:top-24">
              {preview}
              <div className="flex flex-col rounded-xl border border-window-border bg-window-sunken">
                <p className="border-window-border border-b px-4 py-2 font-mono text-[0.6875rem] text-text-muted">
                  {open?.file}
                </p>
                <section
                  // biome-ignore lint/a11y/noNoninteractiveTabindex: a scrolling region takes focus so the keyboard can scroll it
                  tabIndex={0}
                  aria-label={`The lines ${open?.name} changes in ${open?.file}`}
                  className="relative h-44 overflow-y-auto focus-visible:outline-2 focus-visible:outline-text-primary"
                >
                  {lines[level]}
                </section>
                <div className="flex min-h-[6.25rem] items-center border-window-border border-t px-4 py-2 sm:min-h-[3.75rem]">
                  {release ? (
                    <Ran command={deployCommand} output={[release]} />
                  ) : (
                    <p className="text-text-muted text-xs leading-5">
                      No deploy: reload the page, and it shows.
                    </p>
                  )}
                </div>
              </div>
              <p className="text-pretty text-text-muted text-xs leading-5">
                Each flow and design here was deployed in a recorded run with CLI 0.10.0.
              </p>
            </div>
          </div>
        </div>
      </section>
      <section
        aria-labelledby={`${id}-server`}
        className="scroll-mt-20 overflow-x-clip border-border-primary border-t px-6 py-12 md:py-16"
      >
        <div ref={timeline} className="mx-auto flex max-w-6xl flex-col gap-8">
          <SectionHeader
            id={`${id}-server`}
            number="02"
            title="Zitadel owns the security."
            line="Whatever the login looks like, its checks run on Zitadel's server. This is a recorded sign-in through setup's flow, event by event."
          />
          <Timeline lit={lit} />
          <div className="flex flex-col gap-2 border-border-primary border-t pt-5 sm:flex-row sm:flex-wrap sm:items-baseline sm:gap-x-8">
            <p className="font-mono text-text-muted text-xs">A sign-up adds</p>
            {SIGN_UP_EVENTS.map((event) => (
              <p key={event.type} className="flex flex-col gap-0.5 sm:flex-row sm:gap-2">
                <span className="break-words font-mono text-[0.6875rem] text-text-primary leading-5">
                  {event.type}
                </span>
                <span className="text-text-secondary text-xs leading-5">{event.caption}</span>
              </p>
            ))}
          </div>
        </div>
      </section>
    </>
  );
}
