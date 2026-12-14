/** A screen's title: the 24/24 display face. */
export const PAGE_TITLE = "text-foreground font-serif text-2xl leading-6 tracking-tight";

/**
 * The row a list, settings or System screen's title sits in (`docs/styling.md`,
 * "Page wrapper"). A detail screen's `DetailHeader` has its own 24px title row.
 */
export const PAGE_TITLE_ROW = "flex min-h-9 items-center justify-between gap-3";

/**
 * A card's or section's primary title: the 16/20 display face (Figma text
 * style `zitadel/section-heading` in the detail panel components, not the larger
 * `heading-md` token in the exported `4. Custom` collection). Every
 * `DetailSection` title and every top-level section on a detail or settings
 * screen uses it.
 */
export const SECTION_HEADING = "text-foreground font-serif text-base leading-5";

/**
 * A heading inside a card body, under its `SECTION_HEADING`: the 14/20
 * display face (Figma text style `zitadel/subsection-heading`).
 */
export const SUBSECTION_HEADING = "text-foreground font-serif text-sm leading-5";

/** The overline face: display, uppercase 12/16 with 0.72px tracking. Colour is the caller's. */
export const OVERLINE = "font-serif text-xs leading-4 tracking-[0.72px] uppercase";

/** A muted overline: section eyebrows and the label over a meta value. */
export const EYEBROW = `text-muted-foreground ${OVERLINE}`;

/** Head cell of a table inside a panel card: a muted overline, flush with the content edge. */
export const PANEL_HEAD_CELL =
  "h-auto px-0 py-3 font-serif text-xs font-normal tracking-[0.72px] text-muted-foreground uppercase";

/** Body cell of a table inside a panel card. */
export const PANEL_BODY_CELL = "px-0 py-3 text-sm";

/** Head cell of a panel table whose cells past the first are inset 16px; the first sits on the content edge. The caller sets its height. */
export const PANEL_HEAD_CELL_INSET = `${PANEL_HEAD_CELL} px-4 first:pl-0`;

/** Body cell of a panel table whose cells past the first are inset 16px, in a 56px row. */
export const PANEL_BODY_CELL_INSET = `${PANEL_BODY_CELL} h-14 px-4 first:pl-0`;

/**
 * A table inside a panel card, on fixed columns. Below 576px the card scrolls
 * it sideways rather than squeezing the columns.
 */
export const PANEL_TABLE_FIXED = "min-w-[36rem] table-fixed text-sm";

/** An identifier or value in a row or cell (a client ID, a variable's value): monospace, 12px/20px. */
export const MONO_VALUE = "font-mono text-xs leading-5";

/**
 * A secondary reference link (the schema a user is on, the connection a link
 * came from): muted at rest, foreground on hover, never underlined. A primary
 * name link is `RESOURCE_ROW_LINK`; a docs or help link and `Button
 * variant="link"` have their own styles.
 */
export const SECONDARY_LINK =
  "text-muted-foreground hover:text-foreground rounded-sm transition-colors outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50";

/** Form field labels: Arimo, 14px/20px, regular weight. */
export const FIELD_LABEL_TYPOGRAPHY = "font-sans text-sm leading-5 font-normal";
