import { commands } from "vitest/browser";

import type { ServerLoginProps } from "./server-markup";

/**
 * The HTML Qwik's server renderer sends for a login, as the other SDKs' specs get it.
 *
 * The browser project cannot run the server renderer, so this asks Vitest's Node side, which
 * starts the build on first use and reuses it for every later render.
 *
 * @param props - The props to render the server login with.
 * @returns The server markup for those props.
 */
export function serverMarkup(props: ServerLoginProps): Promise<string> {
  return commands.renderServerLogin(props);
}

/**
 * Resumes the server markup in `host`, as a browser does on load.
 *
 * `innerHTML` does not run scripts, so each one is replaced by a live copy: the browser then
 * loads the Qwik loader and the loader resumes the container.
 *
 * @param host - The element holding the server markup.
 */
export function resume(host: HTMLElement): void {
  for (const script of host.querySelectorAll("script")) {
    const live = document.createElement("script");
    for (const { name, value } of script.attributes) {
      live.setAttribute(name, value);
    }
    live.textContent = script.textContent;
    script.replaceWith(live);
  }
}
