import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

/**
 * The one page wrapper every console screen renders in, so every screen starts
 * the same distance under the top bar. Its geometry is in `docs/styling.md`
 * ("Page wrapper").
 *
 * Do not write Tailwind's built-in centring utility name (the "c" word) anywhere
 * in scanned source, even in a comment: its extractor would emit that utility,
 * whose max-width tiers reference the var()-based --zl-breakpoint-* tokens inside
 * an @media condition, which lightningcss cannot minify and the build fails.
 */
export function Page({
  children,
  width = "default",
  fill = false,
  besideSheet = false,
}: {
  children: ReactNode;
  /**
   * How wide the screen's content may grow, centred in the main area:
   * `default` to 1120px, `narrow` to 704px (settings forms), `full` to the
   * main area less its gutters (a table whose columns want the room).
   */
  width?: PageWidth;
  /**
   * On a desktop, exactly the height under the 56px top bar, as a column, so a
   * child with `flex-1 min-h-0` takes what is left instead of guessing it from
   * `100vh` (Branding's card). Content too tall for it still spills over
   * and the page scrolls, so a short window keeps its minimum heights.
   */
  fill?: boolean;
  /**
   * A sheet that is not modal stands open at the right (Events' event
   * drawer): from `xl`, where the two fit side by side, the page ends a
   * gutter before it, so none of the screen sits under the sheet. Narrower,
   * the sheet covers the page's right.
   */
  besideSheet?: boolean;
}) {
  return (
    <div
      className={cn(PAGE, PAGE_WIDTH[width], fill && PAGE_FILL, besideSheet && PAGE_BESIDE_SHEET)}
    >
      {children}
    </div>
  );
}

export type PageWidth = "default" | "narrow" | "full";

const PAGE = "mx-auto w-full px-4 pt-4 pb-8 lg:px-6 lg:pt-5";
/** The content's width and the two gutters the page pads it with: 16px, 24px at `lg`. */
const PAGE_WIDTH: Record<PageWidth, string> = {
  default:
    "max-w-[calc(var(--zl-container-page-default)+(--spacing(8)))] lg:max-w-[calc(var(--zl-container-page-default)+(--spacing(12)))]",
  narrow:
    "max-w-[calc(var(--zl-container-settings)+(--spacing(8)))] lg:max-w-[calc(var(--zl-container-settings)+(--spacing(12)))]",
  full: "",
};
const PAGE_FILL = "lg:flex lg:h-[calc(100svh-3.5rem)] lg:flex-col";
/** The sheets' 520px (`sm:max-w-130`) and the page's 24px gutter. */
const PAGE_BESIDE_SHEET = "xl:pr-136";

/**
 * 12-column content grid with a 24px gutter. Column count
 * is hard-coded as `grid-cols-12` because CSS does not allow a `var()` as the
 * `repeat()` count. Collapses to a single column below `md`.
 */
export function ContentGrid({
  children,
  className = "",
}: {
  children: ReactNode;
  className?: string;
}) {
  return <div className={`grid grid-cols-1 gap-6 md:grid-cols-12 ${className}`}>{children}</div>;
}
