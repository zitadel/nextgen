/**
 * Navigation metadata for the header.
 *
 * The console's own screens are Home and Account, which the signed-in layout
 * links by name. An add-on's screens (Console ADR 0006) carry their entry as
 * `staticData.nav`, and the layout links each in `order`.
 */
import type { ComponentType } from "react";

/** A glyph. Lucide icons satisfy this. */
export type NavIcon = ComponentType<{
  size?: number | string;
  className?: string;
  "aria-hidden"?: boolean;
}>;

/** Where an add-on asked its entry to sit; the header lists them all in one row. */
export type NavView = "portal" | "account" | "settings";

export interface NavMeta {
  /** Header label. */
  label: string;
  /** Where the add-on asked its entry to sit. */
  view?: NavView;
  /** Sort order in the header. */
  order: number;
  /** Glyph (matches the design system's Lucide icon set). */
  icon: NavIcon;
}

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    nav?: NavMeta;
  }
}
