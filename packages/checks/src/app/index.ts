import type { Login } from "../login";
import { launchBrowser } from "./browser";
import { startApp } from "./server";
import type { AppSettings } from "./settings";
import { walkPages } from "./walk";

/**
 * The login an app draws itself, walked through its pages in a browser.
 *
 * Nothing is known about how it was built. The app is told which project to
 * use and is started once for the run; people go where its settings say, read
 * the page and press what it offers. Whether they got in is read in two
 * places that have to agree: the session Zitadel has for them, and a page of
 * the app that names them.
 *
 * @param settings - The app, as `.zitadel/checks.json` names it.
 * @param dir - The folder that holds `.zitadel/`, which the app is started in.
 */
export function appLogin(settings: AppSettings, dir: string): Login {
  return {
    async open(target, idp) {
      // The browser first: finding out that there is none takes no time, and
      // an app may take minutes to build.
      const browser = await launchBrowser(dir);
      const server = await startApp(settings.command, dir, target).catch(async (error) => {
        await browser.close();
        throw error;
      });
      const stop = () => void browser.close().catch(() => undefined);
      target.signal?.addEventListener("abort", stop, { once: true });
      return {
        walk: walkPages({ settings, server, browser, target, idp }),
        async close() {
          target.signal?.removeEventListener("abort", stop);
          await Promise.all([browser.close(), server.stop()]);
        },
      };
    },
  };
}
