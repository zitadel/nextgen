/**
 * The attributes a login template may write on any element, besides the ones
 * an atom takes (`ATOMS` in `./generated/atoms.ts`). `@zitadel/components`
 * sanitiser keeps them and the `{% atom %}` tag accepts them, so the validator
 * here must accept them too; keeping the list in one place stops the two drifting.
 *
 * These are the attributes the browser's safe list leaves out on purpose, because it cannot judge
 * them: styling hooks, ids, slots and form names.
 */
export const COMMON_ATTRS: readonly string[] = [
  "id",
  "class",
  "role",
  "slot",
  "tabindex",
  "lang",
  "dir",
  "alt",
  "title",
  "src",
  "srcset",
  "sizes",
  "href",
  "target",
  "rel",
  "style",
  "name",
  "for",
  "hidden",
  "width",
  "height",
  "loading",
];
