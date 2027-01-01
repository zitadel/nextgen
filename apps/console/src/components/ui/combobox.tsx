import { Check, ChevronDown, X } from "lucide-react";
import type * as React from "react";
import { Fragment, type ReactNode, useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandItemText,
  CommandList,
  CommandSeparator,
  ITEM_FILLED_DESCRIPTION,
} from "@/components/ui/command";
import { IdText } from "@/components/id-text";
import { Badge } from "@/components/ui/badge";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

/**
 * Combobox — a single shared implementation of the design system's `Combobox`
 * family, so callers compose it rather than re-deriving it per screen.
 *
 * shadcn documents the Combobox for this project's `new-york` style as a
 * composition of `Popover` + `Command` rather than shipping a component for it
 * (`registry/new-york-v4/examples/combobox-demo.tsx`); the standalone
 * `registry:ui` combobox belongs to shadcn's newer Base UI track, which this
 * console does not use. This file is that composition, done once.
 *
 * Geometry comes from the design system's Combobox, not from
 * instances on a screen mock — the mock wires `Select`-shaped triggers to
 * Combobox menus, so its trigger differs from the canonical one:
 *
 * - Trigger: default, multiple or invalid, each resting, active, focused or
 *   disabled. `h-9`, `gap-1.5`,
 *   `pl-2.5 pr-1 py-1`, `rounded-md`, `border-input`, `shadow-xs`,
 *   `bg-background dark:bg-input/30`; trailing 24px box holding a 12px chevron.
 * - List: `rounded-md`, `bg-popover`,
 *   `shadow-md`, hairline in `foreground/10`.
 * - Menu item: one-line (32px) and two-line (48px, label over description).
 * - Chip: the removable selection in a multiple trigger.
 */

const TRIGGER_BASE =
  "flex h-9 items-center gap-1.5 rounded-md border border-input bg-background py-1 pr-1 pl-2.5 text-sm shadow-xs outline-none dark:bg-input/30";
const TRIGGER_INTERACTIVE =
  "cursor-pointer focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50";
const TRIGGER_DISABLED = "cursor-not-allowed bg-input/50 opacity-50 dark:bg-input/80";
const TRIGGER_INVALID =
  "border-destructive ring-destructive/20 dark:ring-destructive/40 aria-invalid:ring-[3px]";

/** The list's popover without its width, for a menu drawn like it (`ResourceFilter`). */
export const COMBOBOX_SURFACE = "rounded-md border-foreground/10 p-0";
const LIST = `w-(--radix-popover-trigger-width) ${COMBOBOX_SURFACE}`;

// One-line is 32px; two-line stacks a 14px label over a 12px description and
// measures 48px.
const ITEM_SIMPLE = "h-8 gap-1.5 rounded-sm py-1.5 pr-8 pl-2";
const ITEM_CUSTOM = "gap-1.5 rounded-sm py-1.5 pr-8 pl-2";
/** A row of any height, for a menu drawn like this list. */
export const COMBOBOX_ROW = ITEM_CUSTOM;
// cmdk marks an item active as soon as the list mounts, but every state of
// the design's menu item renders transparent — a resting list must not paint a
// filled row, so the fill is suppressed until the operator points or arrows,
// and a description stays muted with it.
const ITEM_RESTING =
  "data-[selected=true]:bg-transparent data-[selected=true]:**:data-[slot=command-item-description]:text-muted-foreground";
// A badge's tinted text is under 4.5:1 on the `accent` fill in the dark
// theme, so a highlighted row draws it in the row's own foreground; the tint
// keeps its colour.
const BADGE_ON_HIGHLIGHT = "data-[selected=true]:**:data-[slot=badge]:text-accent-foreground";

const CHIP =
  "flex h-[21px] shrink-0 items-center gap-1 rounded-sm bg-muted pl-1.5 text-xs leading-none font-medium text-foreground";
const CHIP_REMOVE = "flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md";

/** The trailing affordance: a 24px box holding a 12px chevron. */
function ComboboxChevron() {
  return (
    <span className="flex size-6 shrink-0 items-center justify-center rounded-md">
      <ChevronDown className="size-3 opacity-50" aria-hidden />
    </span>
  );
}

/**
 * A `Combobox / Item` trigger. `asChild`-style composition is deliberately not
 * used: the multiple variant nests remove buttons, so the trigger is a container
 * with combobox semantics rather than a `<button>`.
 */
export function ComboboxTrigger({
  label,
  open,
  disabled,
  invalid,
  className,
  children,
  onOpen,
  onKeyDown,
  ...props
}: React.ComponentProps<"div"> & {
  /** Accessible name — the control's own label, e.g. "Select project". */
  label: string;
  open: boolean;
  disabled?: boolean;
  invalid?: boolean;
  onOpen: () => void;
}) {
  return (
    // `props` carries what `PopoverTrigger asChild` injects (click handler, ref,
    // `data-state`); dropping it would leave the trigger inert.
    <div
      {...props}
      role="combobox"
      aria-expanded={open}
      aria-label={label}
      aria-disabled={disabled || undefined}
      aria-invalid={invalid || undefined}
      tabIndex={disabled ? -1 : 0}
      className={cn(
        TRIGGER_BASE,
        disabled ? TRIGGER_DISABLED : TRIGGER_INTERACTIVE,
        invalid && TRIGGER_INVALID,
        className,
      )}
      onKeyDown={(event) => {
        onKeyDown?.(event);
        if (disabled) return;
        // WAI-ARIA's combobox pattern opens on Enter, Space and either arrow —
        // arrow-to-open is what a keyboard user reaches for first.
        if (
          event.key === "Enter" ||
          event.key === " " ||
          event.key === "ArrowDown" ||
          event.key === "ArrowUp"
        ) {
          event.preventDefault();
          onOpen();
        }
      }}
    >
      {children}
      <ComboboxChevron />
    </div>
  );
}

/** Placeholder text inside a trigger. */
export function ComboboxPlaceholder({ children }: { children: ReactNode }) {
  return (
    <span className="min-w-0 flex-1 truncate text-left text-muted-foreground">{children}</span>
  );
}

/** The chosen single value inside a trigger. */
export function ComboboxValue({ children }: { children: ReactNode }) {
  return <span className="min-w-0 flex-1 truncate text-left">{children}</span>;
}

/** `Multiple Selection Items` — the chip rail inside a multiple trigger. */
export function ComboboxChips({ children }: { children: ReactNode }) {
  return <span className="flex min-w-0 flex-1 items-center gap-1 overflow-hidden">{children}</span>;
}

/** `Multiple Selection Item` — one removable chip. */
export function ComboboxChip({ label, onRemove }: { label: string; onRemove: () => void }) {
  return (
    <span className={CHIP}>
      <span className="truncate">{label}</span>
      <button
        type="button"
        className={CHIP_REMOVE}
        aria-label={`Remove ${label}`}
        // The chip sits inside the trigger; without this the click would also
        // toggle the popover.
        onPointerDown={(event) => event.stopPropagation()}
        onClick={(event) => {
          event.stopPropagation();
          onRemove();
        }}
      >
        <X className="size-3" aria-hidden />
      </button>
    </span>
  );
}

export interface ComboboxOption {
  value: string;
  label: string;
  /** Second line — renders the two-line 48px row. */
  description?: string;
  /** Optional leading glyph for the row. */
  icon?: ReactNode;
  /**
   * Draws the label as a tinted chip, with the description beside it on one
   * line: for a row that is no value itself but stands for a set of the rows
   * under it, so it is not read as one more of them.
   */
  chip?: "destructive" | "warning" | "secondary";
  /**
   * The description is the row's id: set in the mono face and cut in the
   * middle, so ids that share a prefix still read apart.
   */
  describedById?: boolean;
  /** More words search matches the row by, which the row does not draw. */
  keywords?: string[];
}

/** A run of rows under a caption, as the design's menu label draws it. */
export interface ComboboxGroup {
  heading?: string;
  options: ComboboxOption[];
  /** A hairline under the group, setting it apart from the groups that follow. */
  ruled?: boolean;
}

/**
 * The caption: the design's menu label (`PROJECTS`), set in capitals rather
 * than written in them, so the heading stays readable to assistive technology.
 */
const GROUP = "[&_[cmdk-group-heading]]:tracking-wide [&_[cmdk-group-heading]]:uppercase";

/** What the list says when it has no rows: `CommandEmpty`'s own look. */
const EMPTY = "py-6 text-center text-sm";

/** A footer row's cmdk value, apart from the ids and names options carry. */
const FOOTER_VALUE = "combobox:footer";

/** An action under the list's rows. */
export interface ComboboxFooter {
  label: string;
  icon?: ReactNode;
  onSelect: () => void;
}

/**
 * The popover list: search field, empty state, and rows, in captioned groups
 * when asked, over an optional footer action. `selected` drives the chosen
 * affordance: a Check by default, or a filled row with `indicator="fill"`.
 */
export function ComboboxContent({
  options,
  groups,
  selected,
  searchPlaceholder,
  emptyLabel,
  indicator = "check",
  onSelect,
  /** Keep the popover open on select — multiple selection accumulates. */
  closeOnSelect = true,
  onClose,
  search,
  footer,
  label,
  className,
}: {
  /** The rows, in one group without a caption. Pass `options` or `groups`. */
  options?: ComboboxOption[];
  /** The rows in captioned groups, in order. An empty group is left out. */
  groups?: ComboboxGroup[];
  selected: string[];
  searchPlaceholder: string;
  emptyLabel: string;
  indicator?: "check" | "fill";
  onSelect: (value: string) => void;
  closeOnSelect?: boolean;
  onClose: () => void;
  /**
   * The caller searches: the field shows `query`, and the rows are the caller's
   * answer to it, not cmdk's filtering of them. For a list whose rows come from
   * a server search, which reaches past what the caller holds.
   */
  search?: { query: string; onQueryChange: (query: string) => void };
  /**
   * Actions beneath the rows, each under a rule of its own and reached by arrow
   * like the rows; choosing one closes the list.
   */
  footer?: ComboboxFooter | ComboboxFooter[];
  /** The list's accessible name. */
  label?: string;
  /** For the popover: by default it is as wide as its trigger. */
  className?: string;
}) {
  const [navigating, setNavigating] = useState(false);
  const footers = footer === undefined ? [] : Array.isArray(footer) ? footer : [footer];
  const sections = (groups ?? [{ options: options ?? [] }]).filter(
    (group) => group.options.length > 0,
  );

  // The row cmdk highlights, which Enter picks — held here for a caller's
  // search. Its rows land after the typing that asked for them, and cmdk
  // highlights the first row the moment the query changes, which may be the
  // footer, the only row there was; it keeps that when the matches arrive.
  // So when the rows change and the highlight is not on one, it moves to the
  // first match, as cmdk's own filtering would have put it.
  const [highlight, setHighlight] = useState("");
  const rowValues = sections.flatMap((group) => group.options.map((option) => option.value));
  const rowsKey = rowValues.join("\n");
  const lastRows = useRef(rowsKey);
  useEffect(() => {
    if (!search || lastRows.current === rowsKey) return;
    lastRows.current = rowsKey;
    const first = rowValues[0];
    if (first !== undefined && !rowValues.includes(highlight)) setHighlight(first);
  }, [search, rowsKey, rowValues, highlight]);

  return (
    <PopoverContent
      align="start"
      // Radix makes the popover a dialog, which needs a name of its own.
      aria-label={label ?? searchPlaceholder}
      // This stays mounted while the popover is closed, so a reopened list
      // rests again until the operator points or arrows.
      onCloseAutoFocus={() => setNavigating(false)}
      className={cn(LIST, className)}
    >
      <Command
        // The field's name: cmdk labels its input with this (`aria-labelledby`),
        // which an `aria-label` on the input would not outrank.
        label={searchPlaceholder}
        shouldFilter={!search}
        {...(search && { value: highlight, onValueChange: setHighlight })}
        onPointerMove={() => setNavigating(true)}
        onKeyDown={(event: React.KeyboardEvent) => {
          if (event.key.startsWith("Arrow")) setNavigating(true);
        }}
      >
        <CommandInput
          variant="boxed"
          placeholder={searchPlaceholder}
          // Typing is interaction too: the first match is then what Enter
          // picks, so its row may show it.
          onValueChange={(query) => {
            if (query) setNavigating(true);
            search?.onQueryChange(query);
          }}
          {...(search && { value: search.query })}
        />
        <CommandList label={label}>
          {/* cmdk's empty state counts the rows it shows, and it shows every
              row of a caller's search, the footer among them, so it would
              never say there are no matches. */}
          {search ? (
            sections.length === 0 && (
              <div role="presentation" className={EMPTY}>
                {emptyLabel}
              </div>
            )
          ) : (
            <CommandEmpty>{emptyLabel}</CommandEmpty>
          )}
          {sections.map((group, index) => (
            <Fragment key={group.heading ?? index}>
              <CommandGroup heading={group.heading} className={GROUP}>
                {group.options.map((option) => {
                  const isSelected = selected.includes(option.value);
                  return (
                    <CommandItem
                      key={option.value}
                      // The value is cmdk's name for the row, so it must be unique:
                      // two schemas or projects may share a label. Search matches
                      // the label, the description and the option's keywords.
                      value={option.value}
                      keywords={[
                        option.label,
                        ...(option.description ? [option.description] : []),
                        ...(option.keywords ?? []),
                      ]}
                      className={cn(
                        option.description && !option.chip ? ITEM_CUSTOM : ITEM_SIMPLE,
                        !navigating && ITEM_RESTING,
                        navigating && BADGE_ON_HIGHLIGHT,
                        isSelected &&
                          indicator === "fill" &&
                          `bg-accent text-accent-foreground ${ITEM_FILLED_DESCRIPTION}`,
                      )}
                      onSelect={() => {
                        onSelect(option.value);
                        if (closeOnSelect) onClose();
                      }}
                    >
                      {option.icon}
                      {option.chip ? (
                        <span className="flex min-w-0 flex-1 items-center gap-2">
                          <Badge variant={option.chip}>{option.label}</Badge>
                          {option.description && (
                            <span
                              data-slot="command-item-description"
                              className="truncate text-xs text-muted-foreground"
                            >
                              {option.description}
                            </span>
                          )}
                        </span>
                      ) : (
                        <CommandItemText
                          label={option.label}
                          description={
                            option.description && option.describedById ? (
                              <IdText id={option.description} className="font-mono" />
                            ) : (
                              option.description
                            )
                          }
                        />
                      )}
                      {isSelected && indicator === "check" && (
                        <Check className="absolute right-2 size-4" aria-hidden />
                      )}
                    </CommandItem>
                  );
                })}
              </CommandGroup>
              {group.ruled && <CommandSeparator className="bg-foreground/10" />}
            </Fragment>
          ))}
          {footers.map((action, index) => (
            <Fragment key={action.label}>
              {/* `foreground/10`, as the account menu's hairlines: `border` is
                  the popover's own colour on the dark theme and would not show. */}
              <CommandSeparator alwaysRender className="bg-foreground/10" />
              {/* Shown whatever is typed, the group with its row: it is a way
                  out, not a match. */}
              <CommandGroup forceMount>
                <CommandItem
                  forceMount
                  value={`${FOOTER_VALUE}:${index}`}
                  className={cn(ITEM_SIMPLE, !navigating && ITEM_RESTING)}
                  onSelect={() => {
                    onClose();
                    action.onSelect();
                  }}
                >
                  {action.icon}
                  <span className="min-w-0 flex-1 truncate">{action.label}</span>
                </CommandItem>
              </CommandGroup>
            </Fragment>
          ))}
        </CommandList>
      </Command>
    </PopoverContent>
  );
}

export { Popover as Combobox, PopoverTrigger as ComboboxAnchor };
