import { EllipsisVertical } from "lucide-react";
import type { ComponentProps, MouseEvent, ReactNode } from "react";

import { FormError } from "@/components/form-error";
import { IdText } from "@/components/id-text";
import { Button } from "@/components/ui/button";
import { CopyButton } from "@/components/ui/copy-button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { TableCell, TableHead, TableRow } from "@/components/ui/table";
import type { LoadMoreState } from "@/hooks/use-load-more";
import { useScrollEdges } from "@/hooks/use-scroll-edges";
import { cn } from "@/lib/utils";

import { MONO_VALUE, PAGE_TITLE, PAGE_TITLE_ROW } from "./typography";

/**
 * Shared geometry for the console's resource list screens (Users, Teams,
 * Projects).
 *
 * Every list screen draws the same shell:
 *
 * | Region        | Value                                              |
 * | ------------- | -------------------------------------------------- |
 * | Page          | `Page` (`layout.tsx`): 24px gutter and 20px top at `lg`, 16px below |
 * | Title row     | 36px with or without the Add button (`PAGE_TITLE_ROW`) |
 * | Table top     | 20px under the title row at `lg`, 16px below        |
 * | Table head    | 44px tall, 24px leading / 16px trailing inset       |
 * | Table cell    | 56px tall, 24px inset, 8px block padding            |
 * | Head label    | display face, 12/16, 0.72px tracking, `muted-foreground` |
 * | Row icon      | 16px, stroke 1.5, `muted-foreground`, 10px to label |
 *
 * Columns: the one a row is known by has no width, so it takes what the others
 * leave (`RESOURCE_CELL_LEAD` where the table is not `table-fixed`). A column
 * of short, predictable values is the same width in every table:
 * `RESOURCE_COLUMN`, `ResourceIdCell`, and the row menu, as wide as its cell
 * (`ResourceMenuHead`). What is left is each screen's, and stays narrower than
 * the column a row is known by.
 */

/**
 * The widths of the columns every table shares, for their `ResourceHeadCell`.
 * The minimum holds them where a table is not `table-fixed` and runs wide.
 */
export const RESOURCE_COLUMN = {
  /** 160px: the longest status badge (`Pending purge`) in the cell's inset. */
  status: "w-40 min-w-40",
  /** 180px: a date (`formatDate`), or the head label over it. */
  date: "w-45 min-w-45",
} as const;

/** The table's distance from the title row. */
export const RESOURCE_TABLE_TOP = "mt-4 lg:mt-5";

/** A resource table's text: 12px, which a cell raises where the design does. */
export const RESOURCE_TABLE = "text-xs";

/**
 * The most a name or value cell asks of its column before it truncates: 280px.
 * A column that takes the spare width may still be wider.
 */
export const RESOURCE_CLAMP = "max-w-70";

/**
 * A table on a fractional grid. Below 576px the card scrolls it sideways, as
 * the Users table scrolls, rather than squeezing the columns into cells too
 * narrow to read; the design draws no narrow variant of these tables.
 */
export const RESOURCE_TABLE_FIXED = `min-w-[36rem] table-fixed ${RESOURCE_TABLE}`;

/** A screen's title: the 24/24 display face, shared with the detail shell. */
export const RESOURCE_TITLE = PAGE_TITLE;

/** Controls on a row of the title's own: 8px apart, wrapping among themselves. */
const TITLE_ROW_CONTROLS = "flex min-w-0 basis-full flex-wrap items-center gap-2";

/**
 * The title row of a list screen: the heading with, where the screen has one,
 * its primary action beside it at every width (D19), and any filter beside
 * that. 36px tall (`PAGE_TITLE_ROW`), except where the row is too narrow for a
 * filter, which then takes a row of its own under the title, and where the
 * screen gives it a row `below`.
 */
export function ResourceTitle({
  children,
  action,
  filter,
  filterBelow = false,
  below,
}: {
  children: ReactNode;
  action?: ReactNode;
  /**
   * Controls that narrow the list, beside the action and 8px from it. By the
   * width of the row, not the viewport, since the sidebar takes part of it: too
   * narrow, they drop to their own row under the title while the action keeps
   * the title row (D19). Wide enough, a basis of 0 keeps them on the title row
   * whatever they hold, and they wrap among themselves rather than push the
   * action off it.
   */
  filter?: ReactNode;
  /**
   * Keeps the filter on its own row under the title at every width, for one
   * that wants the row's whole width (Events' search, which fills with chips).
   */
  filterBelow?: boolean;
  /**
   * A row of its own under the title row at every width, flush with the table
   * and filling from the left: a list's `ResourceFilter`, whose chips need the
   * width the title row cannot promise.
   */
  below?: ReactNode;
}) {
  const belowRow = below && <div className={cn(TITLE_ROW_CONTROLS, "order-4")}>{below}</div>;
  if (!filter) {
    return (
      <div className={cn(PAGE_TITLE_ROW, "flex-wrap gap-x-2 gap-y-4")}>
        <h1 className={RESOURCE_TITLE}>{children}</h1>
        <div className="order-2 ml-auto sm:order-3 sm:ml-0">{action}</div>
        {belowRow}
      </div>
    );
  }
  return (
    <div className={cn(PAGE_TITLE_ROW, "@container/title-row flex-wrap gap-x-2 gap-y-4")}>
      <h1 className={RESOURCE_TITLE}>{children}</h1>
      <div
        className={cn(
          "order-3",
          filterBelow
            ? TITLE_ROW_CONTROLS
            : `${TITLE_ROW_CONTROLS} @3xl/title-row:order-2 @3xl/title-row:grow @3xl/title-row:basis-0 @3xl/title-row:justify-end`,
        )}
      >
        {filter}
      </div>
      <div
        className={cn(
          "order-2 ml-auto",
          !filterBelow && "@3xl/title-row:order-3 @3xl/title-row:ml-0",
        )}
      >
        {action}
      </div>
      {belowRow}
    </div>
  );
}

/** The card the table sits on. */
export const RESOURCE_TABLE_WRAP =
  "border-sidebar-border bg-card overflow-x-auto rounded-md border";

/**
 * The `scroll` group the sticky cells read `data-scroll-start` /
 * `data-scroll-end` from. Set only by {@link ResourceScrollCard}, which also
 * sets those attributes.
 */
const RESOURCE_TABLE_SCROLL = "group/scroll";

/**
 * The card of a table whose trailing column (the row menu) and, with
 * `RESOURCE_STICKY_START`, leading column stay put while the rest scrolls under
 * them. It measures the table's overflow and tells the sticky cells which
 * edges have content under them, so their dividers show only then. `as`
 * renders a `section` for a card that is a labelled landmark. Anything else
 * (`className`, `aria-busy`, `aria-label`) is the card's own.
 */
export function ResourceScrollCard({
  as: Tag = "div",
  className,
  ...props
}: ComponentProps<"div"> & { as?: "div" | "section" }) {
  const scroll = useScrollEdges();
  return (
    <Tag
      {...props}
      ref={scroll.ref}
      data-scroll-start={scroll.edges.start || undefined}
      data-scroll-end={scroll.edges.end || undefined}
      className={cn(RESOURCE_TABLE_WRAP, RESOURCE_TABLE_SCROLL, className)}
    />
  );
}

/**
 * The leading column, pinned to the card's left edge from 640px. Its 1px
 * divider shows only while a column is scrolled under it. Raised one step, no
 * more: over the cells scrolling under it, and under the shell's top bar
 * (`z-10`), which the page scrolls it beneath.
 *
 * Below 640px it scrolls with the rest: a phone's card is about 300px wide,
 * and a pinned identity column (up to 280px) beside the pinned menu would
 * leave no room for any column between them.
 */
export const RESOURCE_STICKY_START =
  "sm:sticky sm:left-0 sm:z-1 bg-card sm:group-data-[scroll-start]/scroll:shadow-[inset_-1px_0_0_var(--color-border)]";

/**
 * The trailing column (the row menu), pinned to the card's right edge so the
 * menu is reachable at any width. Its divider shows while columns run on
 * under it.
 */
const RESOURCE_STICKY_END =
  "sticky right-0 z-1 bg-card group-data-[scroll-end]/scroll:shadow-[inset_1px_0_0_var(--color-border)]";

/**
 * The one row tint: `muted` mixed onto the card. It is opaque, so the sticky
 * cells (`RESOURCE_STICKY_BODY`) read it from the row and match it exactly.
 * A row with a colour of its own (a failed event) sets `--row-tint` to its
 * hover colour and `--row-fill` to its resting one, both opaque.
 */
const ROW_TINT = "[--row-tint:color-mix(in_oklab,var(--color-muted)_40%,var(--color-card))]";

/** An open row menu tints its row, marking which row the menu belongs to. */
const ROW_OPEN = `${ROW_TINT} has-[[aria-haspopup][aria-expanded=true]]:bg-[var(--row-tint)]`;

/**
 * A row that navigates tints on hover, and for an open menu, with the same
 * tint. `--row-hover` tells the sticky cells the row hovers at all.
 */
export const ROW_HOVER = `${ROW_OPEN} [--row-hover:var(--row-tint)] hover:bg-[var(--row-tint)]`;

/**
 * A body cell of a sticky column. It must be opaque, or the scrolled cells
 * show through it, so it takes the row's tint (`ROW_HOVER`, `ROW_OPEN`) as a
 * colour rather than layering a translucent fill. The row needs the `group`
 * class. It fades with the row's own `transition-colors`, or it would snap
 * while the rest of the row fades.
 */
export const RESOURCE_STICKY_BODY =
  "transition-colors bg-[var(--row-fill,var(--color-card))] group-hover:bg-[var(--row-hover,var(--row-fill,var(--color-card)))] group-has-[[aria-haspopup][aria-expanded=true]]:bg-[var(--row-tint)]";

/**
 * How tall a table's rows are, set once on its card (`RESOURCE_TABLE_WRAP`)
 * and read by every head and body cell beneath it, so a screen chooses what
 * fits its rows and never restates a height per cell.
 *
 * `comfortable`, the default, is the design's 56px with 8px block padding: a
 * row with a second line under its name, or a mark beside it, under a 44px
 * head. `compact` is 40px with 4px, head and rows alike: one line a row, where
 * the list is read by the screenful (Events). A compact row's menu takes
 * `RowMenu`'s `icon-xs`, the 24px button a narrow menu column sizes itself for.
 */
export const RESOURCE_DENSITY = {
  comfortable: "[--resource-head:2.75rem]",
  compact:
    "[--resource-head:2.5rem] [--resource-row:2.5rem] [--resource-row-pad:0.25rem] [--resource-menu:1.5rem]",
} as const;

export type ResourceDensity = keyof typeof RESOURCE_DENSITY;

/** One body cell: as tall as the table's density (56px by default), inset 24px. */
export const RESOURCE_CELL =
  "h-[var(--resource-row,3.5rem)] px-6 py-[var(--resource-row-pad,0.5rem)]";

/**
 * The row menu's body cell in a narrow menu column: inset 8px, not the cells'
 * 24px, which would make the column 84px wide for one 36px button.
 */
const RESOURCE_MENU_CELL_NARROW =
  "h-[var(--resource-row,3.5rem)] px-2 py-[var(--resource-row-pad,0.5rem)]";

/** A body cell holding secondary text. */
export const RESOURCE_CELL_MUTED =
  "text-muted-foreground h-[var(--resource-row,3.5rem)] truncate px-6 py-[var(--resource-row-pad,0.5rem)] text-sm";

// A copy button beside a value rests hidden and shows on the hover of the row
// or the value it belongs to, or on its own focus, so a keyboard reaches it;
// where there is no hover it always shows. That row or value needs the
// `group` class for the hover.
export const ROW_COPY =
  "shrink-0 opacity-0 group-hover:opacity-100 focus-visible:opacity-100 [@media(hover:none)]:opacity-100";

/**
 * The column a row is known by (a name, a user): it takes the width the other
 * columns leave, so a wide table grows where its longest values are.
 */
export const RESOURCE_CELL_LEAD = "w-full";

/**
 * A row's ID cell: 200px, with the id cut in the middle inside it (`IdText`).
 * `max-w-0` keeps a long id from widening the column. The tooltip keeps the
 * whole id, and the copy button copies it however much of it shows.
 */
export function ResourceIdCell({ id, name }: { id: string; name: string }) {
  return (
    <TableCell className={`${RESOURCE_CELL} w-50 max-w-0 min-w-50`}>
      <span className="flex items-center gap-1">
        <IdText id={id} title={id} className={`${MONO_VALUE} text-foreground`} />
        <CopyButton value={id} label={`Copy the ID of ${name}`} className={ROW_COPY} />
      </span>
    </TableCell>
  );
}

/** A row's leading glyph — the design draws Lucide at stroke 1.5, not the default 2. */
export const RESOURCE_ROW_ICON = "text-muted-foreground size-4 shrink-0";

/** The link in a row's first cell, with the design's 10px icon gap. */
export const RESOURCE_ROW_LINK =
  "text-foreground inline-flex items-center gap-2.5 truncate text-sm font-medium";

/**
 * Whether a click on a resource row should open it.
 *
 * The row is a pointer affordance layered over a real link, and the link owns
 * the modified clicks: cmd/ctrl-click opens a new tab, and letting the row
 * handler run as well would navigate the current one at the same time. A click
 * that lands on any interactive child belongs to that child.
 */
export function opensRow(event: MouseEvent): boolean {
  if (event.defaultPrevented || event.button !== 0) return false;
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return false;
  // `target` is typed `EventTarget`, and only an `Element` can be an interactive
  // child or answer `closest`. Anything else is the row's own click to take,
  // rather than a reason to throw.
  const target = event.target;
  if (!(target instanceof Element)) return true;
  return !target.closest("a, button, input, select, textarea, [role='menuitem']");
}

/** The table's header row: a hairline under it, no hover fill. */
export function ResourceHeaderRow({ children }: { children: ReactNode }) {
  return <TableRow className="border-border border-b">{children}</TableRow>;
}

/**
 * Column header: plain text in the display face, with no button geometry
 * around it.
 */
export function ResourceHeadCell({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <TableHead
      className={cn(
        "text-muted-foreground h-[var(--resource-head,2.75rem)] py-0 pr-4 pl-6 align-middle font-serif text-xs leading-4 tracking-[0.72px] uppercase",
        className,
      )}
    >
      {children}
    </TableHead>
  );
}

/**
 * The header cell over the row menus: blank on screen, "Actions" to a screen
 * reader, so the menu cells have a column header like every other cell.
 * Pinned to the card's right edge, as the {@link ResourceMenuCell}s under it.
 * As wide as that cell: the button (36px, or the density's) and the cells'
 * 24px either side, or 8px when `narrow`, with `ResourceMenuCell narrow`
 * beneath.
 */
export function ResourceMenuHead({
  narrow = false,
}: {
  /**
   * `"phone"`: narrow below `sm` only, where the pinned column would cover the
   * cells it scrolls over.
   */
  narrow?: boolean | "phone";
}) {
  return (
    <TableHead
      className={cn(
        "h-[var(--resource-head,2.75rem)]",
        RESOURCE_STICKY_END,
        narrow === true
          ? "w-[calc(var(--resource-menu,2.25rem)+1rem)] px-2"
          : "w-[calc(var(--resource-menu,2.25rem)+3rem)] px-6",
        narrow === "phone" && "max-sm:w-[calc(var(--resource-menu,2.25rem)+1rem)] max-sm:px-2",
      )}
    >
      <span className="sr-only">Actions</span>
    </TableHead>
  );
}

/**
 * The body cell holding a row's menu, pinned to the card's right edge (so the
 * menu is reachable at any width) and painted as the row is. Under
 * {@link ResourceMenuHead}, in a {@link ResourceScrollCard}. `fill` replaces
 * the row-matching fill for a row that paints its own.
 */
export function ResourceMenuCell({
  narrow = false,
  fill = RESOURCE_STICKY_BODY,
  className,
  ...props
}: ComponentProps<typeof TableCell> & { narrow?: boolean | "phone"; fill?: string }) {
  return (
    <TableCell
      {...props}
      className={cn(
        narrow === true ? RESOURCE_MENU_CELL_NARROW : RESOURCE_CELL,
        narrow === "phone" && "max-sm:px-2",
        "text-right",
        RESOURCE_STICKY_END,
        fill,
        className,
      )}
    />
  );
}

/**
 * A body row. With `onOpen` the whole row opens what its first cell opens (a
 * link, or a disclosure), and `opensRow` keeps it out of that control's way.
 * Clicks from a dialog or menu the row portals out do not open it.
 */
export function ResourceRow({
  onOpen,
  className,
  ...props
}: ComponentProps<typeof TableRow> & { onOpen?: () => void }) {
  return (
    <TableRow
      className={cn("group border-0", ROW_OPEN, onOpen && `cursor-pointer ${ROW_HOVER}`, className)}
      onClick={
        onOpen &&
        ((event) => {
          // A dialog or menu the row renders sits in a portal, but its clicks
          // still bubble here through React's tree.
          if (event.currentTarget.contains(event.target as Node) && opensRow(event)) onOpen();
        })
      }
      {...props}
    />
  );
}

/**
 * The single row a table shows when it has nothing to list. `action` (a
 * button) sits beside the message, and the pair holds to the card's visible
 * edge on a phone, where the empty table still scrolls sideways. `note` is a
 * smaller line under them.
 */
export function ResourceEmptyRow({
  colSpan,
  children,
  action,
  note,
}: {
  colSpan: number;
  children: ReactNode;
  action?: ReactNode;
  note?: ReactNode;
}) {
  return (
    <TableRow className="border-0">
      <TableCell colSpan={colSpan} className="text-muted-foreground h-24 text-center">
        {action ? (
          <span className="sticky left-0 flex w-fit flex-wrap items-center gap-x-3 gap-y-2 sm:static sm:mx-auto">
            {children}
            {action}
          </span>
        ) : (
          children
        )}
        {note && <span className="mt-1 block text-xs">{note}</span>}
      </TableCell>
    </TableRow>
  );
}

/** A row's actions menu: a ghost icon button opening a dropdown of `children`. */
export function RowMenu({
  name,
  size = "icon",
  className,
  contentClassName = "w-40",
  children,
}: {
  /** The row's name, for the trigger's accessible name. */
  name: string;
  /** `icon-xs`: the 24px trigger a detail card's rows draw. */
  size?: "icon" | "icon-xs";
  className?: string;
  contentClassName?: string;
  children: ReactNode;
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size={size}
          aria-label={`Actions for ${name}`}
          className={className}
        >
          <EllipsisVertical aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className={contentClassName}>
        {children}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * `Load more` under a cursor-paginated list (decisions log D5: a button, not
 * pagination controls). Its presence means there is more; its absence means the
 * list is complete.
 *
 * A list whose server may stop reading before a page is full names the button
 * for that (`label`) and says so in a line above it (`note`).
 */
export function LoadMore({
  paging,
  label = "Load more",
  note,
}: {
  paging: LoadMoreState;
  label?: string;
  note?: ReactNode;
}) {
  return (
    <>
      <FormError message={paging.error} className="mt-3" />
      {paging.hasMore && (
        <>
          {note && <p className="text-muted-foreground mt-6 text-center text-sm">{note}</p>}
          <Button
            variant="secondary"
            className={cn("h-9 w-full gap-1.5 px-2.5", note ? "mt-3" : "mt-6")}
            onClick={() => void paging.loadMore()}
            loading={paging.loading}
          >
            {label}
          </Button>
        </>
      )}
    </>
  );
}
