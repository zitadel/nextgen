"use client";

import { useEffect, useRef, useState } from "react";
import { askEvent } from "./hero-ask";
import { prefersReducedMotion, useInView } from "./showcase/motion";

// How long the start window may stay silent before the title keeps its own
// time, longer than the longest ask takes to type and hold, and its pace then.
const QUIET_MS = 7000;
const OWN_MS = 2800;

/**
 * The word the hero's title ends on: what you ship with your agent. It
 * changes with the ask the start window types (hero-ask.ts), each word the
 * subject of its ask (commands.ts' `askSubjects`), so the title and the
 * window tell one thing at a time. Where the window stands still, off
 * screen under the words on a phone or on its terminal tab, the title goes
 * through the words at its own pace. Every word is stacked in one place,
 * the widest holding the line's width, so the title never moves. Before
 * the page hydrates, without script and for reduced motion, the first word
 * stands.
 */
export function HeroSubject({ subjects }: { subjects: readonly string[] }) {
  const root = useRef<HTMLSpanElement>(null);
  const inView = useInView(root);
  const [index, setIndex] = useState(0);
  // The first word is part of the title's own entrance; only a change moves.
  const [moved, setMoved] = useState(false);
  const heard = useRef(0);

  useEffect(() => {
    heard.current = Date.now();
    const read = (event: Event) => {
      heard.current = Date.now();
      const next = (event as CustomEvent<number>).detail % subjects.length;
      setIndex((now) => {
        if (next !== now) setMoved(true);
        return next;
      });
    };
    window.addEventListener(askEvent, read);
    return () => window.removeEventListener(askEvent, read);
  }, [subjects.length]);

  useEffect(() => {
    if (!inView || prefersReducedMotion()) {
      return;
    }
    const timer = setInterval(() => {
      if (Date.now() - heard.current > QUIET_MS) {
        setMoved(true);
        setIndex((now) => (now + 1) % subjects.length);
      }
    }, OWN_MS);
    return () => clearInterval(timer);
  }, [inView, subjects.length]);

  return (
    <span
      ref={root}
      className="inline-grid justify-items-center align-baseline font-heading text-brand tracking-[-0.025em] lg:justify-items-start"
    >
      <span className="sr-only">{subjects[0]}.</span>
      {subjects.map((subject, at) => (
        <span
          key={subject}
          aria-hidden="true"
          className={`whitespace-nowrap [grid-area:1/1] ${
            at === index ? (moved ? "subject-in" : "") : "invisible"
          }`}
        >
          {subject}.
        </span>
      ))}
    </span>
  );
}
