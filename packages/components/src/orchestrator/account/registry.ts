import type { TemplateResult } from "lit";
import { html, literal, type StaticValue } from "lit/static-html.js";

import type { ZitadelProject } from "@zitadel/api/config";

import type { ThemeMode } from "../theme-controller.js";
import type { AppLocales } from "../locales/translations.js";
import { TAB_EXPORTPARTS } from "./parts.js";

import "../zitadel-my-accounts.js";
import "../zitadel-my-api-keys.js";
import "../zitadel-my-apps.js";
import "../zitadel-my-deletion.js";
import "../zitadel-my-details.js";
import "../zitadel-my-password.js";
import "../zitadel-my-passkeys.js";
import "../zitadel-my-sessions.js";
import "../zitadel-my-teams.js";

/**
 * The properties `<zitadel-my-profile>` hands to the element of its active tab. They are the same
 * configuration the element reads on its own, so the embedded element configures itself the way it
 * would standalone.
 */
export interface MyTabProps {
  /**
   * The project handle of the page, when the app set one.
   */
  readonly project: ZitadelProject | undefined;
  /**
   * The project id of the page, when it is set declaratively.
   */
  readonly projectId: string;
  /**
   * The proxy path of the page.
   */
  readonly proxyPath: string;
  /**
   * The URL of the Zitadel backend, when the page sets one.
   */
  readonly url: string;
  /**
   * The publishable key of the page.
   */
  readonly publishableKey: string;
  /**
   * The colour mode of the page, `""` when it is not stated.
   */
  readonly theme: "" | ThemeMode;
  /**
   * The language of the page.
   */
  readonly lang: string;
  /**
   * The locale dictionaries of the page.
   */
  readonly locales: AppLocales | undefined;
  /**
   * The sign-in page the sections link to when a change needs a recent sign-in, or `""` for none.
   */
  readonly signInUrl: string;
}

/**
 * One tab of `<zitadel-my-profile>`: the element it shows for the tab, and the label of the tab.
 */
export interface MyTab {
  /**
   * The id of the tab, which is also the `data-tab` attribute of its button.
   */
  readonly id: string;
  /**
   * The locale key of the tab label, such as `account.details.title`.
   */
  readonly titleKey: string;
  /**
   * Draws the element of the tab, embedded, from the page's configuration.
   *
   * @param props - The configuration of the page.
   * @returns A Lit template of the `<zitadel-my-*>` element.
   */
  render(props: MyTabProps): TemplateResult;
}

/**
 * The tab of one `<zitadel-my-*>` element, which it draws embedded from the page's configuration.
 *
 * @param id - The id of the tab.
 * @param titleKey - The locale key of the tab label.
 * @param tag - The tag of the element.
 * @returns The tab.
 */
function sectionTab(id: string, titleKey: string, tag: StaticValue): MyTab {
  return {
    id,
    titleKey,
    render: (props) => html`<${tag}
      part="tab-content"
      exportparts=${TAB_EXPORTPARTS}
      embedded
      .project=${props.project}
      project-id=${props.projectId}
      proxy-path=${props.proxyPath}
      url=${props.url}
      publishable-key=${props.publishableKey}
      theme=${props.theme}
      .lang=${props.lang}
      sign-in-url=${props.signInUrl}
      .locales=${props.locales}
    ></${tag}>`,
  };
}

/**
 * The tabs of `<zitadel-my-profile>`, in the order the navigation lists them. A section adds its
 * tab here, in the order the page should show it. With none, the page shows who is signed in and
 * nothing else.
 */
export const MY_TABS: readonly MyTab[] = [
  sectionTab("details", "account.details.title", literal`zitadel-my-details`),
  sectionTab("sessions", "account.sessions.title", literal`zitadel-my-sessions`),
  sectionTab("password", "account.password.title", literal`zitadel-my-password`),
  sectionTab("passkeys", "account.passkeys.title", literal`zitadel-my-passkeys`),
  sectionTab("accounts", "account.accounts.title", literal`zitadel-my-accounts`),
  sectionTab("teams", "account.teams.title", literal`zitadel-my-teams`),
  sectionTab("apps", "account.apps.title", literal`zitadel-my-apps`),
  sectionTab("api-keys", "account.api_keys.title", literal`zitadel-my-api-keys`),
  sectionTab("deletion", "account.deletion.title", literal`zitadel-my-deletion`),
];
