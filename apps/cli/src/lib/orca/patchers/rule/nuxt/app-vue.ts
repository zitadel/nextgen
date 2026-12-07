/**
 * The `app.vue` that `nuxi init` and `npm create nuxt` write, from `nuxt/starter`
 * (main, v3 and v4 alike): a wrapping `div`, the route announcer, and the welcome
 * page. Compared with comments and whitespace removed, so a re-indented copy still
 * counts as the starter, and anything the user added does not.
 */
const NUXT_STARTER_APP_VUE = "<template><div><NuxtRouteAnnouncer/><NuxtWelcome/></div></template>";

/**
 * Removes every HTML comment by scanning for `<!--` and the `-->` after it, so a
 * commented-out element does not count as markup. An unclosed comment runs to the
 * end of the file, as it does in HTML.
 *
 * @param source - The file as it is on disk.
 * @returns The file with every comment removed.
 */
function withoutComments(source: string): string {
  const kept: string[] = [];
  let from = 0;
  while (from < source.length) {
    const open = source.indexOf("<!--", from);
    if (open === -1) {
      kept.push(source.slice(from));
      break;
    }
    kept.push(source.slice(from, open));
    const close = source.indexOf("-->", open + 4);
    if (close === -1) {
      break;
    }
    from = close + 3;
  }
  return kept.join("");
}

/**
 * The file's `<template>` block, from its opening tag to the last `</template>`, so
 * nested templates stay inside it and the `<script>` and `<style>` blocks stay out.
 *
 * @param source - The file with its comments removed.
 * @returns The template block, or an empty string when the file has none.
 */
function templateOf(source: string): string {
  const open = source.search(/<template[\s>]/);
  const close = source.lastIndexOf("</template>");
  if (open === -1 || close < open) {
    return "";
  }
  return source.slice(open, close);
}

/**
 * Removes HTML comments and all whitespace, so layout and commentary do not
 * decide what a `.vue` file says.
 *
 * @param source - The file as it is on disk.
 * @returns The file's markup with every comment and whitespace character removed.
 */
function withoutCommentsOrWhitespace(source: string): string {
  return withoutComments(source).replace(/\s+/g, "");
}

/**
 * Whether `app.vue` is still the unchanged starter that a Nuxt scaffold leaves, so
 * replacing it cannot discard anything the user wrote.
 *
 * @param source - The file as it is on disk.
 * @returns `true` when the file is the starter, ignoring comments and whitespace.
 */
export function isNuxtStarterAppVue(source: string): boolean {
  return withoutCommentsOrWhitespace(source) === NUXT_STARTER_APP_VUE;
}

/**
 * Whether a Vue file renders Nuxt's page router anywhere in its template, which is
 * what makes the `pages/` directory show at all. A commented-out element does not
 * count.
 *
 * @param source - The file as it is on disk.
 * @returns `true` when the file contains a `<NuxtPage>` or `<nuxt-page>` element.
 */
export function rendersNuxtPage(source: string): boolean {
  return /<nuxt-?page[\s/>]/i.test(templateOf(withoutComments(source)));
}
