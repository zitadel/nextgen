import { atomPartNames } from "../exportparts.js";

/**
 * The part names an embedded `<zitadel-my-*>` element stamps itself. A section that adds a
 * structural node adds its part name here, so that `<zitadel-my-profile>` re-exports it.
 */
export const SECTION_PARTS: readonly string[] = [
  "element",
  "section",
  "section-title",
  "state",
  "retry",
  "sign-in",
  "form",
  "control",
  "action",
  "actions",
  "confirm",
  "confirm-question",
  "note",
  "list",
  "item",
  "item-body",
  "item-title",
  "item-detail",
  "badge",
  "group",
  "scopes",
  "scope",
];

/**
 * The `exportparts` value of an element nested in `<zitadel-my-profile>`: every section part and
 * every atom part, under the names they have on the element itself.
 */
export const TAB_EXPORTPARTS: string = [...SECTION_PARTS, ...atomPartNames].join(", ");
