import {
  type CreateFlow201,
  type CreateFlow201Step,
  type CreateFlow201StepFieldsItem,
  type CreateFlowBody,
  CreateFlowBodyPurpose,
  type SubmitFlowStepBody,
  type SubmitFlowStepBodyChallengeResponse,
  type SubmitFlowStepBodyFields,
} from "@zitadel/api/generated/model";
import {
  FlowConsentScopesInvalidError,
  FlowCookieExpiredError,
  FlowdefNotFoundError,
  FlowdefPurposeMismatchError,
  FlowInvalidPurposeError,
  FlowProofInvalidError,
  FlowRateLimitedError,
  FlowRestartRequiredError,
  FlowSsoUserSchemaMismatchError,
  ProjNotFoundError,
  RelNoDefaultError,
  RelNotDeployedError,
  ReqInvalidError,
} from "@zitadel/api/generated/errors";
import {
  ApiError,
  apiErrorMessage,
  HttpClientError,
  HttpGoneError,
  HttpNotFoundError,
} from "@zitadel/api/runtime/fetch";
import {
  isAccountName,
  isFlowPurpose,
  isTeamId,
  signInOptionsFromQuery,
  type SignInOptions,
} from "@zitadel/api/runtime/sign-in-options";
import { leavesDocument } from "../internal/leaves-document.js";
import { SessionBroadcast } from "../session/broadcast.js";
import { Session } from "../state/domains/session/index.js";
import { zitadelTrustmarkInnerHtml } from "../internal/attribution-markup.js";
import type { Liquid, Template } from "liquidjs";
import { Task, TaskStatus } from "@lit/task";
import { css, html, LitElement, nothing, type PropertyValues } from "lit";
import { customElement, state } from "lit/decorators.js";
import { property } from "../internal/property.js";

import "../atoms/index.js";
import type { ZlConsent, ZlFieldInputDetail, ZlSubmitDetail } from "../atoms/index.js";
import { unsafeHTML } from "lit/directives/unsafe-html.js";

import { emit } from "../internal/emit.js";
import { escapeHtml } from "../internal/escape-html.js";
import {
  exchangeSession,
  getCurrentStep,
  startFlow as apiStartFlow,
  submitStep as apiSubmitStep,
} from "./api-client.js";
import { armAssetFallbacks } from "./asset-fallback.js";
import { validateBranding } from "./branding-validator.js";
import { resolveLogoUrl } from "./branding.js";
import type { ResolvedTheme } from "./theme-controller.js";
import type { Branding } from "./branding.js";
import { stampExportparts } from "./exportparts.js";
import { CONSENT_SCOPES_FIELD } from "./consent-choices.js";
import { createLiquidEngine, localiseFlowErrorKeys, stepNotice, stepTexts } from "./liquid.js";
import { type Locale, Translations } from "./locales/index.js";
import { patchMandatoryGates } from "./mandatory-gates.js";
import { solveSignupPow, stopIfAborted } from "./signup-pow.js";
import { resolveApi } from "./resolve-api.js";
import { returnPathFromLocation } from "./return-path.js";
import { createSanitiser, type Sanitiser } from "./sanitiser/index.js";
import { ZitadelSurface } from "./surface.js";
import type { FlowError, FlowIdentity, LiquidContext } from "./template-context.js";
import { TEMPLATE_NAMES } from "./template-names.js";

import layoutChromeCss from "./templates/layout-chrome.css?inline";

/**
 * The uniform value contract every input atom exposes (`<zl-field>`,
 * `<zl-select>`, `<zl-checkbox>`, and any future field atom). The orchestrator
 * reads and restores field values exclusively through `formValue`, so it never
 * has to know an atom's tag or internal shape — a new field type works with no
 * change here.
 */
type FieldAtom = HTMLElement & { formValue: string };

/**
 * The reserved action that starts an external sign-in, fixed by the flow
 * submit contract (`flow-submit-request.yaml`): it is the one action name the
 * engine interprets itself rather than looking up in the step's actions.
 */
const SSO_ACTION = "sso";

/** The purpose of a flow when neither `purpose`, `flow-purpose` nor the page's query names one. */
const DEFAULT_PURPOSE: CreateFlowBodyPurpose = "login";

/** Narrow a rendered named element to the `formValue` field-atom contract. */
function isFieldAtom(el: Element): el is FieldAtom {
  return typeof (el as Partial<FieldAtom>).formValue === "string";
}

/**
 * `<zitadel-login>` — the auth-UI orchestrator.
 *
 * Drives the typed `@zitadel/api` Flow API directly: `POST /flows`
 * starts a flow, `POST /flows/{flow_id}/submit` advances it. Renders each step
 * through LiquidJS, sanitises the output via DOMPurify, and mounts the
 * result inside a real `<form>` element in its Shadow DOM via Lit's
 * `unsafeHTML` directive. Atom CustomEvents (`zl-input` / `zl-submit`)
 * and the form's native `submit` event feed back into the
 * submit cycle.
 *
 * Form participation: the orchestrator owns the `<form>` so Enter submits,
 * browsers offer "save password" prompts, and password managers / autofill
 * see a real form. Each `<zl-field>` is form-associated (see
 * `docs/design/branding/form-participation.md`) so its value participates in
 * the form even though it lives inside its own shadow root. The shadow root
 * also delegates focus, and after each step swap focus moves to the first
 * field so screen-reader and keyboard users land in a sensible spot.
 *
 * Session/state: the server is stateless between requests — each flow's
 * HttpOnly `_zflow_{flow_id}` cookie carries orchestration state. We always run with
 * `credentials: "include"` (set in `api-client.ts`). The flow handle (`id`)
 * may rotate on pivots/pops; we re-read it from every response.
 *
 * Spec sources:
 * - `docs/design/flowengine/flow-engine-guide.md`
 * - `docs/design/branding/templates.md`
 * - `docs/design/branding/tokens.md`
 * - `docs/design/branding/schema.md`
 * - `docs/design/branding/form-participation.md`
 * - `docs/design/flowengine/template-security.md`
 */

/**
 * The flow handle a provider callback left in the URL, if any.
 *
 * The identity-provider callback finishes by navigating the browser back to
 * the `return_target` the sso submission sent, which is the page the sign-in
 * started on with `?flow=<id>` set (see {@link returnTargetFor}) -- a full
 * page load, so nothing of the previous document survives to carry the
 * handle. Reading it here means every host page resumes correctly without
 * code of its own; doing it per framework would mean the same few lines in
 * each of the scaffolded templates, and a page that forgot them would silently
 * restart the flow instead of completing the sign-in.
 *
 * A handle from the URL is not a capability: `GET /flows/{flow_id}` only answers
 * when the sealed flow cookie names that same id, so an id someone else put
 * there resolves to nothing.
 */
function flowIdFromLocation(): string {
  if (typeof window === "undefined") {
    return "";
  }
  try {
    return new URLSearchParams(window.location.search).get(FLOW_QUERY_PARAM) ?? "";
  } catch {
    return "";
  }
}

/** The query parameter the orchestrator reads the flow id from after a provider callback. */
const FLOW_QUERY_PARAM = "flow";

/**
 * The query parameter the authorization endpoint sends the browser to the
 * login page with: the handle of the OAuth authorization request the sign-in
 * answers.
 */
const AUTH_REQUEST_QUERY_PARAM = "auth_request";

/**
 * The handle of the authorization request this page was opened for, or `""`.
 * Read from the URL each time it is needed rather than kept from mount: a
 * restarted flow and a provider's callback both come back to the same URL,
 * and both still answer the same request.
 *
 * The handle is not a capability: the server starts a flow for it only from
 * the browser that holds the request's cookie, so a handle someone else put
 * in a link opens nothing.
 */
function authRequestFromLocation(): string {
  if (typeof window === "undefined") {
    return "";
  }
  try {
    return new URLSearchParams(window.location.search).get(AUTH_REQUEST_QUERY_PARAM) ?? "";
  } catch {
    return "";
  }
}

/**
 * The sign-in options the page's query carries (`account_name`, `flow_purpose`, `team_id`), as
 * `signIn()` and the server guards write them. A value that is not acceptable is left out.
 *
 * @returns The options the query carries, without the ones that are absent or not acceptable.
 *
 * @example
 * ```ts
 * // At https://app.example.com/login?flow_purpose=register&team_id=t1
 * signInOptionsFromLocation(); // { flowPurpose: "register", teamId: "t1" }
 * ```
 */
function signInOptionsFromLocation(): SignInOptions {
  if (typeof window === "undefined") {
    return {};
  }
  return signInOptionsFromQuery(new URLSearchParams(window.location.search));
}

/**
 * The value of an attribute when it is acceptable. Any other value is dropped with a warning that
 * names the attribute and never holds the value.
 *
 * @param value - The attribute value.
 * @param check - Whether a value is acceptable.
 * @param attribute - The attribute name, for the warning.
 * @returns The value when it is acceptable or empty, otherwise an empty string.
 */
function acceptableAttribute(
  value: string,
  check: (text: string) => boolean,
  attribute: string,
): string {
  if (!value || check(value)) {
    return value;
  }
  console.warn(`[zitadel-login] the ${attribute} attribute is not acceptable and is ignored.`);
  return "";
}

/**
 * The sign-in options a flow starts with, once the attributes and the page's query are combined.
 */
interface StartOptions {
  /**
   * The purpose to start the flow with.
   */
  readonly flowPurpose: CreateFlowBodyPurpose;

  /**
   * Whether the purpose comes from the page's query and not from an attribute.
   */
  readonly purposeFromUrl: boolean;

  /**
   * The account name to pre-fill, or an empty string when none is set.
   */
  readonly accountName: string;

  /**
   * The team to scope the sign-in to, or an empty string when none is set.
   */
  readonly teamId: string;
}

/**
 * Combine the attributes of the element with the options of the page's query. An attribute that is
 * set wins over the query parameter of the same meaning.
 *
 * An `account-name` or `team-id` attribute that is not acceptable is ignored with a warning, and the
 * query parameter applies. The `flow-purpose` and `purpose` attributes are sent as they are, without
 * a check. `purpose` is the older name of `flow-purpose`, and wins over the query when it is set,
 * `login` included.
 *
 * @param attributes - The values the element holds.
 * @param query - The options the page's query carries, without the ones that are not acceptable.
 * @returns The purpose to start with, which is `login` when nothing else sets one,
 *   whether that purpose comes from the query, and the account name and the team id, each empty when
 *   none is set.
 */
function resolveStartOptions(
  attributes: Pick<ZitadelLogin, "purpose" | "flowPurpose" | "accountName" | "teamId">,
  query: SignInOptions,
): StartOptions {
  const explicit = attributes.flowPurpose || attributes.purpose || "";
  const linked = query.flowPurpose && isFlowPurpose(query.flowPurpose) ? query.flowPurpose : "";
  return {
    flowPurpose: explicit || linked || DEFAULT_PURPOSE,
    purposeFromUrl: !explicit && linked !== "",
    accountName:
      acceptableAttribute(attributes.accountName, isAccountName, "account-name") ||
      query.accountName ||
      "",
    teamId: acceptableAttribute(attributes.teamId, isTeamId, "team-id") || query.teamId || "",
  };
}

/**
 * The provider a new flow asks the page to start without a click
 * (`step.sso_hint`), when Claude's or ChatGPT's connector sign-up sent the
 * person here. Claimed once per authorization request in this tab: a person
 * who comes back from the provider, or a flow that starts over, sees the
 * usual choice instead of being sent away again. Without session storage
 * (a sandboxed frame) the hint is not followed, since nothing would stop a
 * second round trip.
 */
function claimSsoHint(authRequest: string, hint: string | undefined): string {
  if (!authRequest || !hint || typeof window === "undefined") return "";
  const key = `zitadel-login:sso-hint:${authRequest}`;
  try {
    if (window.sessionStorage.getItem(key) !== null) return "";
    window.sessionStorage.setItem(key, hint);
  } catch {
    return "";
  }
  return hint;
}

/**
 * The page URL the callback sends the browser back to, with this flow's id
 * in the query so the reload resumes the flow (see {@link flowIdFromLocation}).
 * Set, not appended: a page already carrying `?flow=` from an earlier return
 * would otherwise send two ids.
 */
function returnTargetFor(flowId: string): string {
  const target = new URL(window.location.href);
  target.searchParams.set(FLOW_QUERY_PARAM, flowId);
  return target.toString();
}

/**
 * Drop the `flow` handle from the URL, keeping every other parameter and the
 * hash, so a reload does not resume a flow the server refused to continue.
 */
function clearFlowIdFromLocation(): void {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (!url.searchParams.has(FLOW_QUERY_PARAM)) return;
  url.searchParams.delete(FLOW_QUERY_PARAM);
  history.replaceState(history.state, "", url);
}

/** API error codes the element words itself, by the text key it shows for each. */
const KNOWN_ERROR_TEXT_KEYS: Readonly<Record<string, string>> = {
  "flow.auth_request_invalid": "error.auth_request_invalid",
  "flow.cookie_invalid": "error.flow_cookie_missing",
};

/** Autocomplete tokens that mark a field's value as a credential. */
const SECRET_AUTOCOMPLETE_TOKENS = ["current-password", "new-password", "one-time-code"];

/** Whether a field holds a password or one-time code. */
function isSecretField(field: CreateFlow201StepFieldsItem): boolean {
  if (field.type === "password") return true;
  const tokens = (field.autocomplete ?? "").toLowerCase().split(/\s+/);
  return tokens.some((token) => SECRET_AUTOCOMPLETE_TOKENS.includes(token));
}

/** `values` without the ones `step`'s secret fields hold. */
function withoutSecrets(
  values: Record<string, string>,
  step: CreateFlow201Step,
): Record<string, string> {
  const secrets = new Set((step.fields ?? []).filter(isSecretField).map((field) => field.name));
  if (secrets.size === 0) return values;
  return Object.fromEntries(Object.entries(values).filter(([name]) => !secrets.has(name)));
}

/** The `code` of a Flow API error envelope, or "" for anything else. */
function apiErrorCode(error: unknown): string {
  if (!(error instanceof ApiError)) return "";
  const { body } = error;
  return typeof body === "object" && body !== null && "code" in body
    ? String((body as { code: unknown }).code)
    : "";
}

/**
 * The request fields a `req.invalid` envelope names (`details.details.fields`),
 * or none for any other error.
 */
function apiErrorFields(error: unknown): string[] {
  if (!(error instanceof ApiError)) return [];
  const details = (error.body as { details?: { details?: { fields?: unknown } } } | null)?.details;
  const fields = details?.details?.fields;
  return Array.isArray(fields) ? fields.filter((field) => typeof field === "string") : [];
}

/**
 * Whether the server refused to start a flow because of the purpose of the request, so that another
 * purpose can start one. A missing flow definition counts only when the request names none, because
 * otherwise the name is what the server did not find.
 *
 * @param error - The error the flow start failed with.
 * @param request - The request the server refused.
 * @returns `true` for a refusal of the purpose, `false` for every other error.
 */
function isPurposeRefusal(error: unknown, request: CreateFlowBody): boolean {
  if (error instanceof FlowInvalidPurposeError || error instanceof FlowdefPurposeMismatchError) {
    return true;
  }
  if (error instanceof FlowdefNotFoundError) {
    return !request.flow_definition_name;
  }
  return error instanceof ReqInvalidError && apiErrorFields(error).includes("purpose");
}

/** Where a `<zitadel-login>` gets its project id, for errors about it. */
const PROJECT_ID_FIX =
  "Check the `project-id` attribute, `configureZitadel({ projectId })` or the `project` handle.";

/**
 * The server's envelope names what was wrong (a code, and for `req.invalid`
 * the fields), but not that the value came from one of the element's
 * attributes. Rewraps the codes a misconfigured element produces with the
 * attribute, the value `request` sent and the fix, and the codes a project
 * with nothing deployed produces with the deploy that fixes it, keeping the
 * envelope as `cause`; every other error passes through.
 */
function describeStartError(error: unknown, projectId: string, request: CreateFlowBody): unknown {
  const { purpose, flow_definition_name: flowName } = request;
  const described = (message: string) => new Error(`<zitadel-login> ${message}`, { cause: error });
  if (error instanceof ReqInvalidError) {
    const fields = apiErrorFields(error);
    if (fields.includes("purpose")) {
      return described(
        `flow-purpose or purpose="${purpose}" is not a flow purpose. ` +
          `Use one of: ${Object.values(CreateFlowBodyPurpose).join(", ")}.`,
      );
    }
    if (fields.includes("flow_definition_name")) {
      return described(
        `flow-name="${flowName}" is not a flow name. A name starts with a lowercase ` +
          `letter and holds only lowercase letters, digits and hyphens, as the \`name\` ` +
          `in your flow file does.`,
      );
    }
    if (fields.includes("project_id")) {
      return described(`"${projectId}" is not a project id. ${PROJECT_ID_FIX}`);
    }
  } else if (error instanceof ProjNotFoundError) {
    return described(`no project "${projectId}" exists on this server. ${PROJECT_ID_FIX}`);
  } else if (error instanceof FlowdefNotFoundError) {
    return described(
      flowName
        ? `flow-name="${flowName}" does not match any active flow definition in this ` +
            `project. Check the \`name\` in your flow file and that it has been deployed ` +
            `(\`zitadel deploy\`).`
        : `no active flow definition serves purpose "${purpose}" in this project. ` +
            `Deploy one whose \`purposes\` include "${purpose}" (\`zitadel deploy\`).`,
    );
  } else if (error instanceof FlowdefPurposeMismatchError) {
    return described(
      `flow-name="${flowName}" matched a flow definition that does not serve ` +
        `purpose "${purpose}".`,
    );
  } else if (error instanceof RelNoDefaultError) {
    return described(
      `project "${projectId}" has nothing deployed to its primary origins. Deploy its ` +
        `configuration (\`zitadel deploy\`).`,
    );
  } else if (error instanceof RelNotDeployedError) {
    return described(
      `project "${projectId}" has nothing deployed to this page's origin. Deploy its ` +
        `configuration (\`zitadel deploy\`); an origin the project does not list needs ` +
        `\`zitadel origin add <origin> --kind primary\` first.`,
    );
  }
  return error;
}

/**
 * Orchestrator element `<zitadel-login>` — drives a login flow end to end and
 * surfaces its progress through the public `zitadel-*` events.
 *
 * @fires {CustomEvent<ZitadelFlowStepDetail>} zitadel-flow-step - A new flow step was rendered.
 * @fires {CustomEvent<ZitadelFlowInputDetail>} zitadel-flow-input - A field in the current step changed.
 * @fires {CustomEvent<ZitadelFlowRedirectDetail>} zitadel-flow-redirect - The flow is navigating to an external target.
 * @fires {CustomEvent<ZitadelFlowCompleteDetail>} zitadel-flow-complete - The flow reached a terminal step.
 * @fires {CustomEvent<ZitadelFlowErrorDetail>} zitadel-flow-error - The flow failed; carries the error message.
 */
@customElement("zitadel-login")
export class ZitadelLogin extends ZitadelSurface {
  static override shadowRootOptions: ShadowRootInit = {
    ...LitElement.shadowRootOptions,
    delegatesFocus: true,
  };

  // Host layout defaults. A bare custom element is inline-level, which makes
  // it collapse to content width when dropped into a `display: flex` parent
  // and never reach the orchestrator's intended full-bleed shell. We claim
  // the page by default; host pages that want to constrain the orchestrator
  // can still set `width`/`min-height` on the element directly.
  static override styles = css`
    :host {
      display: block;
      width: 100%;
    }
  `;

  // `variant` and `theme` come from `ZitadelSurface`. Login adds one
  // variant-specific behavior on top of the shared surface polarity: `page`
  // focuses the first field on load, `widget` never steals focus.

  /**
   * What the visitor is doing, which selects the entry step of the flow. The older name of
   * {@link flowPurpose}: both set the same thing, and {@link flowPurpose} wins when both are set.
   * A `purpose` that is set, `login` included, wins over the page's `flow_purpose` query
   * parameter. When it is unset, the parameter decides, and `login` applies when there is none.
   *
   * @defaultValue unset, which starts a `login` flow unless the page's `flow_purpose` says otherwise
   */
  @property({ type: String }) accessor purpose: CreateFlowBodyPurpose | undefined = undefined;

  /**
   * The screen to open, such as `"register"` for the sign-up screen.
   *
   * It sets the same thing as {@link purpose}, and wins over it when both are set. When unset, and
   * `purpose` is unset or `login`, the `flow_purpose` query parameter of the page is used, which
   * `signIn()`, the server `ensureAuthenticated()` and the `signedIn()` guards set; a value of that
   * parameter that is not a known purpose is ignored. A value set here is sent as it is, without a
   * check, and the server refuses a purpose that it does not know.
   *
   * @defaultValue unset, so {@link purpose} applies
   * @example "register"
   */
  @property({ type: String, attribute: "flow-purpose" })
  accessor flowPurpose: CreateFlowBodyPurpose | "" = "";

  /**
   * The account name to pre-fill in the sign-in field, such as an email address.
   *
   * It must have at most 254 characters and no control or bidirectional control character. The widget never submits it for
   * the user and never looks it up, and the login hint of an authorization request takes its place.
   * When unset, the `account_name` query parameter of the page is used. It is visible in the URL
   * and in logs, and carries no secret. A value that is not acceptable is ignored with a warning.
   *
   * @example "ada@example.com"
   */
  @property({ type: String, attribute: "account-name" }) accessor accountName = "";

  /**
   * The team to scope the sign-in to.
   *
   * It must have at most 128 characters and no control or bidirectional control character. When unset, the `team_id` query
   * parameter of the page is used. A value that is not acceptable is ignored with a warning.
   *
   * @example "team-1"
   */
  @property({ type: String, attribute: "team-id" }) accessor teamId = "";

  /**
   * Name of the flow definition to run, matching the `name` in its flow
   * file. When set, the server resolves that definition directly instead
   * of picking one by audience. Omit to run the project's default flow.
   */
  @property({ type: String, attribute: "flow-name" }) accessor flowName = "";

  /**
   * URL to navigate to after a successful embedded sign-in. When set, the
   * orchestrator exchanges the terminal `handoff_token` via the generated
   * API client (setting the session cookie) and then performs a full
   * navigation so host middleware can observe the cookie.
   *
   * The navigation returns to the path the page's `next` query parameter
   * names, when that is a path on this origin: every server SDK's middleware
   * sends a signed-out request for a protected route to the login page with
   * `?next=<path>`. Without one, or with {@link forcePostSignInUrl}, it goes
   * to this URL. For `complete: "redirect"` the orchestrator follows
   * `redirect_uri` instead and does not run the exchange.
   */
  @property({ type: String, attribute: "post-sign-in-url" }) accessor postSignInUrl = "";

  /**
   * Go to {@link postSignInUrl} after sign-in even when the page's `next`
   * query parameter names a path to return to. For a host that keeps a value
   * of its own in `next`, such as the console, whose `next` is relative to its
   * deployment prefix and already joined with it in `postSignInUrl`.
   */
  @property({ type: Boolean, attribute: "force-post-sign-in-url" })
  accessor forcePostSignInUrl = false;

  /**
   * Existing flow handle to resume rather than start a new flow. When set,
   * the orchestrator hits `GET /flows/{flow_id}` instead of `POST /flows` on
   * mount, so a page reload after a network blip can re-render the same
   * step without losing collected state. A handle that no longer resolves
   * starts a new flow instead, with a console warning.
   *
   * Leaving it empty falls back to the `flow` query parameter, which is how a
   * provider callback hands the flow back (see {@link flowIdFromLocation}), so
   * a host page needs no code of its own for external sign-in to finish.
   * Unset, `null` or `""` all mean "no handle".
   */
  @property({ type: String, attribute: "resume-flow-id" })
  get resumeFlowId(): string {
    return this.#resumeFlowId;
  }
  set resumeFlowId(value: string | null | undefined) {
    this.#resumeFlowId = value || "";
  }
  #resumeFlowId = "";

  /**
   * Hide the show/hide button on password fields. The button is shown by
   * default — NIST SP 800-63B recommends offering it — so this is an opt-out,
   * named negatively because a boolean attribute can only switch something
   * on. Local to the embedding page, and applied to the rendered fields
   * directly, so it holds for custom templates too.
   */
  @property({ type: Boolean, attribute: "suppress-password-toggle" })
  accessor suppressPasswordToggle = false;

  /**
   * Preview mode, for an operator surface such as the console's branding
   * screen. Set, the element starts the flow as usual so the step it paints
   * is the one the project serves, then shows it in the named state and
   * submits nothing: form submits, actions, back and passkey ceremonies are
   * dropped, links are not followed, and no completion is acted on. Fields
   * stay editable so focus and filled styling can be seen. Changing the value
   * re-applies the state to the step already loaded; it does not start another
   * flow.
   *
   * - `default`: the step as a visitor first sees it.
   * - `validation_error`: every required field flagged, as an empty submit
   *   would be.
   * - `submission_error`: the form-level banner a failed submit shows.
   * - `loading`: the busy treatment of a submit in flight.
   * - `success`: the terminal screen. It is the step named by
   *   {@link previewSuccessStep}, since the flow's own terminal step is not
   *   known until the server walks the flow to it.
   *
   * Only the purpose's entry step can be previewed: a later step exists
   * only once the server has walked the flow to it.
   */
  @property({ type: String, attribute: "preview-state" }) accessor previewState:
    | LoginPreviewState
    | "" = "";

  /**
   * The terminal step the `success` preview paints, for a flow definition that
   * names it differently from the default flow's `done`. Its texts follow the
   * server's `<step>.title` / `<step>.description` convention.
   */
  @property({ type: String, attribute: "preview-success-step" }) accessor previewSuccessStep = "";

  /**
   * The preview state in effect: {@link previewState} when it names a known
   * state, otherwise none, so a mistyped attribute leaves a working login
   * rather than one that silently submits nothing.
   */
  private get preview(): LoginPreviewState | "" {
    const state = this.previewState;
    return (LOGIN_PREVIEW_STATES as readonly string[]).includes(state) ? state : "";
  }

  /**
   * BCP 47 language tag (e.g. `"de"`, `"en-US"`). The widget resolves this
   * to a built-in locale dictionary. Falls back to auto-detection from
   * `document.documentElement.lang` or `navigator.language` when empty.
   */
  @property({ type: String }) override accessor lang = "";

  /**
   * Custom locale dictionaries keyed by language code. Entries may be
   * partial — each is merged over the built-in dictionary for its language,
   * so a preset like {@link businessLocales} (or a hand-written subset) is
   * directly assignable. The `en` entries also fill whatever another language
   * has no text for ({@link Translations}):
   *
   * ```ts
   * import { businessLocales } from "@zitadel/components";
   * loginElement.locales = businessLocales;
   * // or override individual keys:
   * loginElement.locales = { en: { "identifier.title": "Welcome" } };
   * ```
   */
  @property({ attribute: false }) accessor locales:
    | Readonly<Record<string, Partial<Locale>>>
    | undefined;

  @state() private accessor response: CreateFlow201 | null = null;

  @state() private accessor branding: Branding | undefined = undefined;

  @state() private accessor loading = false;

  /** Terminal step that navigates away, so its screen is never painted. */
  @state() private accessor completing = false;

  @state() private accessor startupError: string | null = null;

  /**
   * The action of the submit in flight, so only the control that started it
   * shows progress. Set and cleared with `loading`, which is what re-renders.
   */
  private pendingAction: string | null = null;

  @state() private accessor formValues: Record<string, string> = {};

  /**
   * The step the server served, kept while previewing so every preview state
   * derives from the same response rather than from the last one shown.
   */
  private previewBase: CreateFlow201 | null = null;

  /**
   * Set while the next commit repaints a preview state, so `updated` treats
   * it like a theme flip (restore typed values, leave focus alone) rather
   * than a step swap that moves focus into the form. Non-reactive.
   */
  private previewRepaint = false;

  /**
   * Old values of the properties that changed while detached, replayed on reattach.
   */
  private readonly heldChanges = new Map<PropertyKey, unknown>();

  /**
   * Whether an update was skipped while detached. A load that settles then
   * asks for an update without naming a property, so {@link heldChanges}
   * alone would not bring it back on reattach.
   */
  private skippedWhileDetached = false;

  /**
   * What a step renders with: the dictionary for the page's language, the
   * LiquidJS engine and the sanitiser. Each loads on demand in its own chunk
   * (the translation the page shows, the engine, and DOMPurify where the
   * browser has no `setHTML()`), all three at once. The loader shows until they
   * are there, a change of `lang` or `locales` loads them again, and a load that
   * fails (a chunk gone after a deploy, say) shows its error until a later
   * load succeeds ({@link loadError}).
   */
  private readonly rendering = new Task(this, {
    args: () => [this.resolveLanguage(), this.locales] as const,
    task: async ([language, locales]) => {
      const translations = Translations.load(language, locales);
      const [loaded, sanitiser, engine] = await Promise.all([
        translations,
        createSanitiser(),
        createLiquidEngine({
          locale: translations.then(({ texts }) => texts),
          language,
        }),
      ]);
      return { translations: loaded, engine, sanitiser };
    },
    onError: (error) => this.reportError(error),
  });

  /**
   * Why the last load of what the page renders with failed, while that is the
   * latest load: the task's own status, so switching back to a language that
   * loads clears it without touching the flow's {@link startupError}.
   *
   * @returns The message, or `null` when the last load did not fail.
   */
  private get loadError(): string | null {
    return this.rendering.status === TaskStatus.ERROR ? errorMessage(this.rendering.error) : null;
  }

  /**
   * The theme the last commit rendered with. The template output carries the
   * resolved side's mark, so a theme change rewrites the string and
   * `unsafeHTML` rebuilds the form — which drops what the visitor had typed
   * unless it is put back.
   */
  private lastRenderedTheme: ResolvedTheme | null = null;

  /**
   * Cached compiled tenant template, keyed by source string and the engine that
   * parsed it, whose filters hold its locale. Re-rendering on
   * every `formValues` change otherwise re-parses the same template.
   */
  private tenantTemplateCache: { source: string; engine: Liquid; template: Template[] } | null =
    null;

  /**
   * Whether the widget currently owns a same-document history entry (the
   * "sentinel"). The sentinel exists so the browser's back gesture fires
   * `popstate` instead of leaving the page. Exactly one sentinel is on
   * the stack at a time: it is pushed when a step with a `kind: "back"`
   * action renders, re-armed by `onPopState` after the browser consumes
   * it, and retired by `applyResponse` when a step without a back action
   * renders. The entry reuses the current URL, so the host page's
   * location (including any hash-router fragment) is never modified.
   */
  private armed = false;

  /**
   * Set immediately before a self-initiated `history.back()` so the
   * resulting `popstate` is ignored instead of being interpreted as a
   * user back gesture.
   */
  private ignoreNextPop = false;

  /** Bound `popstate` handler stored for cleanup in `disconnectedCallback`. */
  private readonly handlePopState = this.onPopState.bind(this);

  override createRenderRoot(): HTMLElement | DocumentFragment {
    const root = super.createRenderRoot();
    if (root instanceof ShadowRoot) {
      // jsdom 29 partially implements `adoptedStyleSheets` — the property
      // exists but isn't iterable. Treat a missing iterable as the empty
      // list so the orchestrator boots in unit tests without crashing.
      const existing: readonly CSSStyleSheet[] = Array.isArray(root.adoptedStyleSheets)
        ? root.adoptedStyleSheets
        : [];
      const sheet = new CSSStyleSheet();
      sheet.replaceSync(layoutChromeCss);
      root.adoptedStyleSheets = [...existing, sheet];
      root.addEventListener("zl-input", this.handleAtomInput as EventListener);
      // Editing any control (or dismissing the alert) retires the current
      // step error. `zl-change` covers <zl-checkbox>/<zl-select>, which
      // don't emit `zl-input`; the clearing is imperative DOM surgery so
      // the rendered step string stays byte-identical and the subtree
      // (including any in-flight <zl-passkey>) is never rebuilt mid-edit.
      root.addEventListener("zl-change", this.handleAtomEdited as EventListener);
      root.addEventListener("zl-dismiss", this.handleAlertDismiss as EventListener);
      // <zl-button> dispatches `zl-submit` for both primary submits and
      // secondary actions; the orchestrator picks the right path based on
      // the button's `type` and `action`.
      root.addEventListener("zl-submit", this.handleAtomSubmit as EventListener);
      root.addEventListener("click", this.handleDelegatedAction as EventListener);
      root.addEventListener("click", this.handlePreviewLink);
      root.addEventListener("auxclick", this.handlePreviewLink);
      // Native <form> submit fires on Enter inside any field and after the
      // browser's autofill / save-password handshake. Intercept it so we can
      // hand off to our flow-submit cycle without the page reloading.
      root.addEventListener("submit", this.handleFormSubmit as EventListener);
      // <zl-passkey> emits `zl-passkey-result` after a successful WebAuthn
      // ceremony. Auto-submit the proof so the user doesn't have to click
      // "Continue" — the ceremony IS the submission (ADR 013).
      root.addEventListener("zl-passkey-result", this.handlePasskeyResult as EventListener);
      // <zl-passkey> emits `zl-passkey-error` when the ceremony fails or is
      // cancelled. Surface the error on the current step.
      root.addEventListener("zl-passkey-error", this.handlePasskeyError as EventListener);
      // <zl-sso-providers> emits `zl-sso-select` when a provider button is
      // chosen. The answer is a non-terminal step carrying `redirect_url`,
      // which `applyResponse` follows on its way out.
      root.addEventListener("zl-sso-select", this.handleSsoSelect as EventListener);
    }
    return root;
  }

  /**
   * Updates with what changed while detached ({@link shouldUpdate}).
   */
  override connectedCallback(): void {
    super.connectedCallback();
    for (const [name, oldValue] of this.heldChanges) {
      this.requestUpdate(name, oldValue);
    }
    this.heldChanges.clear();
    if (this.skippedWhileDetached) {
      this.skippedWhileDetached = false;
      this.requestUpdate();
    }
    if (typeof window !== "undefined") {
      window.addEventListener("popstate", this.handlePopState);
    }
  }

  override disconnectedCallback(): void {
    this.signupSolve?.abort();
    this.signupPrepare?.controller.abort();
    super.disconnectedCallback();
    if (typeof window !== "undefined") {
      window.removeEventListener("popstate", this.handlePopState);
    }
  }

  /**
   * Start the flow after the first render rather than in `connectedCallback`.
   * Frameworks that wrap web components (e.g. `@lit/react` in the console)
   * attach the element first and then assign object properties (`branding`,
   * `locale`) via setters. `connectedCallback` runs synchronously on attach
   * — before any setters from a wrapper's effects/refs — so reading those
   * properties there sees stale defaults. `firstUpdated` runs after Lit's
   * first render, by which time setters from the wrapping framework have
   * fired.
   */
  protected override firstUpdated(): void {
    // Defer so `startFlow()` can set `loading` without scheduling a second
    // update before Lit finishes this commit (change-in-update warning).
    queueMicrotask(() => void this.startFlow());
  }

  /**
   * The texts for the resolved language, with the `locales` map merged over
   * the built-in copy; bundled English until {@link rendering} has loaded.
   *
   * @returns The translations the element renders with.
   */
  private resolveTranslations(): Translations {
    return (
      this.rendering.value?.translations ??
      Translations.english(this.resolveLanguage(), this.locales)
    );
  }

  /**
   * The texts for the resolved language, by key.
   *
   * @returns The texts of {@link resolveTranslations}.
   */
  private resolveLocale(): Locale {
    return this.resolveTranslations().texts;
  }

  /**
   * The language tag the widget renders in. Priority: explicit `lang` attr →
   * `navigator.language` (user preference) → `document.documentElement.lang`
   * (page default).
   */
  private resolveLanguage(): string {
    return (
      this.lang ||
      (typeof navigator !== "undefined" ? navigator.language : "") ||
      (typeof document !== "undefined" ? document.documentElement.lang : "")
    );
  }

  /**
   * Resolves once the element has rendered with what {@link rendering} loads,
   * so `await el.updateComplete` sees the step rather than the loader. A
   * failed load resolves too: it renders as the startup error.
   *
   * @returns Whether the update completed without another pending.
   */
  protected override async getUpdateComplete(): Promise<boolean> {
    await super.getUpdateComplete();
    await this.rendering.taskComplete.catch(() => undefined);
    return super.getUpdateComplete();
  }

  /**
   * Skips an update while the element is detached and holds what changed, so
   * the next attach updates with every property that changed meanwhile: what
   * the element loads on demand can finish after it left the page, and
   * `updated` needs to see the step or value that changed then. Skipping,
   * rather than pausing, keeps `updateComplete` settling while detached.
   *
   * @param changed - The properties that changed, with their old values.
   * @returns Whether to update now.
   */
  protected override shouldUpdate(changed: PropertyValues<this>): boolean {
    if (this.isConnected) {
      return super.shouldUpdate(changed);
    }
    for (const [name, oldValue] of changed) {
      if (!this.heldChanges.has(name)) {
        this.heldChanges.set(name, oldValue);
      }
    }
    this.skippedWhileDetached = true;
    return false;
  }

  override willUpdate(changed: PropertyValues<this>): void {
    if (changed.has("previewState") && this.previewState && !this.preview) {
      console.warn(
        `[zitadel-login] preview-state="${this.previewState}" is not a preview state ` +
          `(${LOGIN_PREVIEW_STATES.join(", ")}); running the flow for real.`,
      );
    }
    const previewChanged =
      changed.has("previewState") || (changed.has("previewSuccessStep") && this.preview !== "");
    if (previewChanged && this.response) {
      // A flow already on screen becomes the base when preview is switched on
      // after mount; leaving preview restores it as it was served and lets
      // the flow run for real from there.
      this.previewBase ??= this.response;
      this.applyPreviewState();
      if (!this.preview) this.previewBase = null;
      // A preview holds no history entry; a flow resumed from one takes the
      // entry its step calls for.
      this.syncBackSentinel(this.preview ? null : this.response.step);
    }
    this.applySurfaceTheme(this.branding);
    this.setAttribute("aria-busy", this.loading ? "true" : "false");
  }

  /**
   * Set on the fields rather than written by the template: the toggle is the
   * embedding page's choice, not the flow's, so it reaches ejected templates
   * without their cooperation. Runs before the fresh fields' first render, so
   * the button never flashes in or out.
   */
  private applyPasswordToggle(root: ShadowRoot): void {
    // Compared, not passed through: an unset framework prop arrives as
    // `undefined`, which must keep the default (toggle shown).
    const enabled = this.suppressPasswordToggle !== true;
    // Every built-in dictionary carries the key, and a custom one can only
    // override it, so the guard below only satisfies the index type.
    const label = this.resolveLocale()["action.show_password"];
    for (const field of root.querySelectorAll("zl-field")) {
      field.passwordToggle = enabled;
      if (label) field.passwordToggleLabel = label;
    }
  }

  override updated(changed: PropertyValues<this>): void {
    // Re-stamp part forwarding and widget-mode chrome on every commit:
    // `unsafeHTML` re-parses whenever the rendered string changes (step
    // swap, loading toggle, error dismiss), replacing previously stamped
    // nodes. The template's `zl-page-shell` sits in a different shadow
    // scope, so the variant reaches it as a stamped attribute, not a
    // `:host([variant])` selector.
    if (this.shadowRoot) {
      stampExportparts(this.shadowRoot);
      // A configured-but-dead logo_url/hero_url is invisible everywhere else
      // in the pipeline; this is the only layer that can see the image fail.
      armAssetFallbacks(this.shadowRoot);
      const widget = this.variant !== "page";
      for (const shell of this.shadowRoot.querySelectorAll("zl-page-shell")) {
        shell.toggleAttribute("data-widget", widget);
        // CSS-level so it also covers user-ejected templates: the rule in
        // layout-chrome.css hides `.zl-card-title`/`.zl-card-subtitle`
        // visually while keeping the step's accessible name.
        // `=== true` because `toggleAttribute`'s `force` is an *optional*
        // boolean: passing `undefined` (what a framework wrapper sends for an
        // unset optional prop) is treated as omitted, so it *toggles* instead
        // of setting — flipping the header on and off on every commit. (Other
        // non-booleans are coerced to a boolean; only `undefined` toggles.)
        shell.toggleAttribute("data-suppress-header", this.suppressHeader === true);
      }
      // Stamped on the card too: its header REGION must leave the flex flow
      // (zl-card.css) or the card keeps a blank 32px header band — the
      // slotted headings alone going sr-only doesn't collapse the region.
      for (const card of this.shadowRoot.querySelectorAll("zl-card")) {
        card.toggleAttribute("data-suppress-header", this.suppressHeader === true);
      }
      this.applyPasswordToggle(this.shadowRoot);
    }
    const previousTheme = this.lastRenderedTheme;
    this.lastRenderedTheme = this.themeController.theme;

    const props = changed as Map<string, unknown>;
    if (props.has("response") && this.previewRepaint) {
      this.previewRepaint = false;
      // A preview state is not a step the visitor reached: keep focus where
      // the operator has it (the state selector) and put typed values back.
      // Not on the first paint, which focuses as any mount does.
      if (props.get("response") != null) {
        void this.restoreValuesAfterRender();
        return;
      }
    }
    if (props.has("response")) {
      // `changed` holds the OLD value: nullish (`null` initializer, or
      // undefined when the property never changed before) means this commit
      // applied the first response — the initial paint, not a user-driven
      // step swap.
      void this.hydrateStepAfterRender(props.get("response") == null);
      return;
    }
    if (props.has("loading")) {
      // The loading toggle rebuilds the step from the server's field values:
      // put back what was typed, which a submit reads again after a sign-up
      // check, so the fields show what it sends.
      void this.restoreValuesAfterRender();
      return;
    }
    if (previousTheme !== null && previousTheme !== this.lastRenderedTheme) {
      // A flip mid-step is not a step change: restore what was typed, but
      // leave focus where the visitor put it.
      void this.restoreValuesAfterRender();
    }
  }

  /**
   * Apply captured values and move focus once the new step has fully
   * rendered. This commit produces the step's field/action atoms, but those
   * render their own shadow DOM on a later microtask — so await this element's
   * update *and* the child atoms' first render before touching them, rather
   * than guessing a frame with `requestAnimationFrame`.
   *
   * Focus on the *initial* response is page-mode-only: a dedicated login
   * route should focus its first field, but a widget embedded further down
   * an arbitrary page must not steal focus and scroll-jump on load. Step
   * swaps are user-initiated, so focus moves in both modes.
   */
  private async hydrateStepAfterRender(initial = false): Promise<void> {
    await this.restoreValuesAfterRender();
    if (!initial || this.variant === "page") {
      this.moveFocusToFirstField(initial && this.variant === "page");
    }
  }

  /**
   * Put captured values back once the rebuilt subtree has rendered. Awaits the
   * child atoms' own first render before touching them, rather than guessing a
   * frame with `requestAnimationFrame`.
   */
  private async restoreValuesAfterRender(): Promise<void> {
    await this.updateComplete;
    const atoms = this.shadowRoot?.querySelectorAll<LitElement>(
      "zl-field, zl-select, zl-checkbox, zl-consent, zl-button",
    );
    if (atoms) {
      await Promise.all(Array.from(atoms).map((atom) => atom.updateComplete));
    }
    this.applyValuesToFields();
    this.syncConsentAllow();
  }

  /** The consent step's choices of scopes, when the step offers any. */
  private consentChoices(): ZlConsent[] {
    if (!this.response?.step.consent) return [];
    return Array.from(this.shadowRoot?.querySelectorAll<ZlConsent>("zl-consent") ?? []).filter(
      (consent) => consent.choices.length > 0,
    );
  }

  /**
   * The consent step's choice of scopes, when the step offers one. A template
   * that renders it more than once keeps the copies in step
   * ({@link handleAtomEdited}), so the first speaks for all.
   */
  private consentChoice(): ZlConsent | null {
    return this.consentChoices()[0] ?? null;
  }

  /**
   * Granting no API scope of a step that offers some is a deny, which has its
   * own action: allow stays off until the visitor ticks one, and deny is never
   * held back.
   */
  private syncConsentAllow(): void {
    const consent = this.consentChoice();
    if (!consent) return;
    const allow = this.shadowRoot?.querySelector<HTMLElement>('zl-button[action="accept"]');
    allow?.toggleAttribute("disabled", !consent.allowsGrant);
  }

  override render() {
    const startupError = this.startupError ?? this.loadError;
    if (startupError) {
      // Same chrome a step renders into (page shell + card), because this is
      // still the login surface — just one that could not start. Without the
      // shell the alert lands bare in the top-left corner of an otherwise
      // empty page, which reads as a broken app rather than as auth reporting
      // a problem: the most common trigger is a misconfigured origin, where
      // the first step paints normally and only the submit fails.
      return html`<form class="zl-mount" novalidate>
        <zl-page-shell>
          <zl-card>
            <zl-alert severity="error">${startupError}</zl-alert>
          </zl-card>
        </zl-page-shell>
      </form>`;
    }
    // `completing` holds the loader through the terminal step: painting a
    // success screen the host immediately navigates away from shows the user
    // two confirmations for one sign-in.
    const rendering = this.rendering.value;
    if (!this.response || !rendering || this.completing) {
      return html`<slot name="loader"></slot>`;
    }
    const rendered = this.injectAttribution(
      this.renderStep(this.response.step, rendering.engine, rendering.sanitiser),
    );
    return html`<form
      class="zl-mount"
      part="form"
      novalidate
      aria-busy=${this.loading ? "true" : "false"}
    >
      ${this.renderPairedIdentifier()}${unsafeHTML(`${rendered}<!--${this.errorRevision}-->`)}
    </form>`;
  }

  /**
   * Renders `step.identifier` as the control a password manager pairs with the
   * password input. No `name` keeps it out of every submission; clipping it
   * rather than `display:none` or `type="hidden"` keeps a manager able to see
   * it. It lives here and not in the template because the sanitiser drops a
   * raw `<input>` from template output, so ejected templates get it for free.
   *
   * `value` is the attribute, not a `.value` property binding: a manager
   * reading the markup has to find the address there, and the control is
   * readonly and untabbable, so it can never go dirty and drift from it.
   *
   * It precedes the password in the form, where a manager looks for the
   * username, which also makes it the shadow root's focus delegate. Focus
   * that lands on it is handed to the step's first control.
   */
  private renderPairedIdentifier() {
    const identifier = this.response?.step.identifier;
    if (!identifier?.value) return nothing;
    return html`<input
      id="zl-paired-identifier"
      type="text"
      part="paired-identifier"
      readonly
      tabindex="-1"
      aria-hidden="true"
      autocomplete=${identifier.autocomplete}
      value=${identifier.value}
      @focus=${() => this.moveFocusToFirstField()}
      style="position:absolute;width:1px;height:1px;margin:-1px;padding:0;border:0;overflow:hidden;clip-path:inset(50%);white-space:nowrap"
    />`;
  }

  /**
   * Inject the attribution badge into the rendered template's
   * `<zl-page-shell>` footer slot. The attribution must live INSIDE the
   * page-shell so it sits within the 100vh viewport rhythm (the pill sits
   * 24px below the card, both centred on the page). It can't be a sibling of the page-shell because
   * the page-shell already occupies the full viewport height.
   *
   * This markup is appended AFTER `renderStep` has sanitised the Liquid
   * output, so it is not run through DOMPurify. It is orchestrator-owned and
   * any tenant-supplied values (`custom_link`) are escaped via `escapeHtml`.
   */
  private injectAttribution(rendered: string): string {
    // A template that names where the trustmark goes wins over the footer slot.
    // The split designs use it to keep the mark with their form column: the
    // shell's footer spans both panes, so it would otherwise sit 24px below the
    // *row*, and the row is as tall as the brand pane rather than the card.
    // `ALLOW_DATA_ATTR` keeps the anchor through the sanitiser, which may have
    // normalised it to `data-zl-attribution-anchor=""`.
    const anchor = /<div\s+data-zl-attribution-anchor(?:="")?\s*>\s*<\/div>/;
    if (anchor.test(rendered)) {
      // Suppressed attribution replaces the anchor with nothing, so the form
      // column does not keep a 24px gap below an element that renders empty.
      return rendered.replace(anchor, this.renderAttributionHtml("inline"));
    }
    const html = this.renderAttributionHtml("footer");
    if (!html) return rendered;
    if (rendered.includes("</zl-page-shell>")) {
      return rendered.replace("</zl-page-shell>", `${html}</zl-page-shell>`);
    }
    return rendered + html;
  }

  /**
   * The branding a template renders against, with `logo_url` already resolved
   * to the mark for the active side. Templates read one logo field and get the
   * right file per surface; the per-side URLs stay on `theme` for a template
   * that wants to reach them itself.
   */
  private brandingForTemplate(): Branding | Record<string, never> {
    if (!this.branding) {
      return {};
    }
    const logoUrl = resolveLogoUrl(this.branding, this.themeController.theme);
    return { ...this.branding, logo_url: logoUrl };
  }

  /**
   * "Secured with Zitadel" attribution chrome injected into every
   * template's page-shell footer slot. Reads `branding.attribution`, which
   * the wire contract does not carry, so the mark always renders.
   */
  private renderAttributionHtml(placement: "footer" | "inline" = "footer"): string {
    const attribution = this.branding?.attribution;
    const show = attribution?.show_zitadel !== false;
    const custom = attribution?.custom_link;
    if (!show && !custom) {
      return "";
    }
    // The design sets the trustmark as plain text beside the logotype rather
    // than inside a chip, and draws a badge beside it. The widget does not
    // render that badge: nothing on the flow response carries a duration to
    // put in it, and an invented one would be worse than none. It exposes the
    // position instead — the `attribution-trailing` slot — so a host that does
    // have something true to say there can say it. The console's claim page is
    // the first: it knows how long the project can still be claimed.
    //
    // A `<slot>` is `display: contents` by default, so an unfilled one is not
    // a flex item and contributes no gap. Every existing embed renders exactly
    // as it did.
    const mark = custom
      ? `<a class="zl-trustmark__mark" part="attribution-mark" href="${escapeHtml(
          String(custom.href),
        )}">${escapeHtml(String(custom.label))}</a>`
      : `<a class="zl-trustmark__mark" part="attribution-mark" href="https://zitadel.com" aria-label="Secured with Zitadel">${zitadelTrustmarkInnerHtml()}</a>`;
    const slot = placement === "footer" ? ` slot="footer"` : "";
    return `<div${slot} part="attribution" class="zl-attribution zl-trustmark">${mark}<slot name="attribution-trailing"></slot></div>`;
  }

  /**
   * Set while a fresh flow replaces one the server refused to continue
   * (`flow.restart_required`, `flow.cookie_expired` for a flow cookie that lapsed, or
   * `flow.sso_user_schema_mismatch` for an SSO
   * sign-in the user's schema cannot complete). It bypasses the resume handle, puts the notice
   * on the new first step, and refuses a second restart until a step renders,
   * so a server that keeps refusing cannot loop the widget.
   */
  private restarting = false;

  /** The step error the fresh flow opens with, set by the refusal that restarted it. */
  private restartNotice = "error.flow_restart_required";

  private async startFlow(): Promise<void> {
    this.loading = true;
    this.startupError = null;
    let hinted = "";
    try {
      // Resolve inside the try so a missing configuration surfaces through
      // `handleTransportError` (rendered as `startupError`) rather than as an
      // unhandled promise rejection from `firstUpdated`'s microtask.
      const { project: cfg, client } = resolveApi(
        this.project,
        this.projectAttrs,
        "<zitadel-login>",
      );
      if (!cfg.projectId) {
        throw new Error(
          "<zitadel-login> requires a project id (the `project-id` attribute, " +
            "`configureZitadel({ projectId })`, or a `project` handle) to start a flow.",
        );
      }
      let wire: CreateFlow201 | undefined;
      const resumeId = this.restarting ? "" : this.resumeFlowId || flowIdFromLocation();
      if (resumeId) {
        try {
          wire = await getCurrentStep(client, cfg, resumeId);
        } catch (error) {
          // A handle can outlive its flow: the cookie window closed during
          // the external sign-in, so the browser no longer sends the flow's
          // cookie (404), or the flow finished in another tab (410). This is
          // still the sign-in page, and a startup error would leave it with
          // no way forward, so start over. Logged so a host passing a wrong
          // handle does not get a silent restart.
          const gone = error instanceof HttpNotFoundError || error instanceof HttpGoneError;
          if (!gone) throw error;
          console.warn(`[zitadel-login] flow ${resumeId} no longer resolves; starting a new flow.`);
        }
      }
      if (!wire) {
        const projectId = cfg.projectId;
        const authRequest = authRequestFromLocation();
        const options = resolveStartOptions(this, signInOptionsFromLocation());
        const request: CreateFlowBody = {
          purpose: options.flowPurpose,
          ...(this.flowName ? { flow_definition_name: this.flowName } : {}),
          ...(authRequest ? { auth_request_id: authRequest } : {}),
          ...(options.accountName || options.teamId
            ? {
                hint: {
                  ...(options.accountName ? { login_name: options.accountName } : {}),
                  ...(options.teamId ? { team_id: options.teamId } : {}),
                },
              }
            : {}),
        };
        const fallback: CreateFlowBody = { ...request, purpose: DEFAULT_PURPOSE };
        const canFallBack = options.purposeFromUrl && request.purpose !== fallback.purpose;
        wire = await apiStartFlow(client, cfg, request).catch((error: unknown) => {
          if (!canFallBack || !isPurposeRefusal(error, request)) {
            throw describeStartError(error, projectId, request);
          }
          // A purpose that only a link asked for must never take the sign-in page down: a
          // project may have no flow for it, so start the page's own purpose instead. Every
          // other error is reported as it is.
          console.warn(
            `[zitadel-login] the flow_purpose "${request.purpose}" of the URL cannot start a flow; starting "${fallback.purpose}".`,
          );
          return undefined;
        });
        wire ??= await apiStartFlow(client, cfg, fallback).catch((error: unknown) => {
          throw describeStartError(error, projectId, fallback);
        });
        // A flow started over after a refusal shows why instead.
        if (!this.restarting && !this.preview) {
          hinted = claimSsoHint(authRequest, wire.step.sso_hint);
        }
      }
      if (this.restarting) {
        wire = { ...wire, step: { ...wire.step, error: this.restartNotice } };
      }
      void this.applyResponse(wire);
      // Symmetric with `submit()`: every applied step announces itself, the
      // first one included. A host app driving its own chrome from the step
      // (progress, headings, analytics) would otherwise see nothing until
      // after the visitor's first submit.
      emit(this, "zitadel-flow-step", { step: wire.step });
    } catch (error) {
      if (await this.restartIfRequired(error)) return;
      this.handleTransportError(error);
    } finally {
      this.loading = false;
    }
    // After `loading` has settled: the `loading` preview holds it back up.
    if (this.preview) this.applyPreviewState();
    // After `loading` has settled too, which `submit` waits for. The step
    // must still offer the provider: the response may have been replaced.
    if (hinted && this.response?.step.sso_providers?.some((p) => p.id === hinted)) {
      void this.submit(SSO_ACTION, undefined, hinted);
    }
  }

  /**
   * Derive the shown step from {@link previewBase} for {@link previewState}.
   * Sets `response` directly, as a passkey error does, rather than through
   * `applyResponse`: nothing here is a new server step, so history and
   * completion must not react to it.
   */
  private applyPreviewState(): void {
    const base = this.previewBase;
    if (!base) return;
    const state = this.preview;
    this.stepErrorDismissed = false;
    this.loading = state === "loading";
    const next = previewResponse(base, state, this.previewSuccessStep || "done");
    // Same object for `default` right after the start: no repaint to flag,
    // and the initial paint keeps its own focus rule.
    if (next === this.response) return;
    this.previewRepaint = true;
    this.response = next;
  }

  /**
   * Start a fresh flow when the server says this one cannot continue (a
   * parked identity whose connection no longer fits, or a flow cookie that
   * expired while the step stood open). Returns whether it did;
   * a second refusal before any step rendered is reported as an ordinary
   * error instead. A provider identity linked to a user of another schema
   * also starts a fresh flow, but its notice does not ask the visitor to start
   * again, since the same provider can never succeed here.
   *
   * A missing flow cookie (`flow.cookie_invalid`) does not start a fresh flow:
   * the browser did not send the cookie, as from a cross-site frame, and it
   * would not send the fresh flow's cookie either. It is shown as an error.
   */
  private async restartIfRequired(error: unknown): Promise<boolean> {
    if (
      this.restarting ||
      !(
        error instanceof FlowRestartRequiredError ||
        error instanceof FlowCookieExpiredError ||
        error instanceof FlowSsoUserSchemaMismatchError
      )
    ) {
      return false;
    }
    this.restartNotice =
      error instanceof FlowSsoUserSchemaMismatchError
        ? "error.sso_user_schema_mismatch"
        : "error.flow_restart_required";
    this.restarting = true;
    this.resumeFlowId = "";
    // Values typed into the refused flow (a password included) must not be
    // merged into the fresh step and submitted on a new attempt.
    this.formValues = {};
    clearFlowIdFromLocation();
    await this.startFlow();
    return true;
  }

  private async applyResponse(wire: CreateFlow201): Promise<void> {
    this.signupSolve?.abort();
    this.restarting = false;
    // A move reconnects the widget before the answer resumes, so only a widget
    // that is really gone drops it; a host's own listener removes it later.
    if (!this.isConnected && (wire.step.complete || wire.step.redirect_url)) {
      return;
    }
    // A fresh response carries fresh (or no) errors — un-dismiss.
    this.stepErrorDismissed = false;
    const preview = this.preview !== "";
    // Decided before the step is assigned: `maybeCompleteFlow` navigates a
    // turn later, and by then the terminal screen has already painted. A
    // preview navigates nowhere, so it never holds the loader for it.
    this.completing = !preview && navigatesOnComplete(wire, this.postSignInUrl);
    // A secret is for the step it was typed on: a step that offers another
    // account, or a later step that asks for a password again, starts empty.
    // A re-render of the same step (a refused value) keeps what was typed.
    const leaving = this.response?.step;
    if (leaving !== undefined && leaving.name !== wire.step.name) {
      this.formValues = withoutSecrets(this.formValues, leaving);
    }
    this.response = wire;
    const { branding, issues } = validateBranding(wire.branding, {
      renderingOrigin: this.ownerDocument.location.origin,
    });
    this.branding = branding;
    this.themeController.setBranding(branding);
    if (issues.length > 0) {
      console.warn("[zitadel-login] branding payload has issues:", issues);
    }
    // Defaults seed every declared field; existing entries (typed input,
    // carry-over from prior steps) win on conflict.
    this.formValues = { ...collectInitialValues(wire.step), ...this.formValues };

    // A preview never leaves the step it shows: it takes no history entry,
    // makes no trip to a provider, exchanges no handoff and tells no host the
    // visitor signed in. The served step becomes what its states derive from.
    if (preview) {
      this.previewBase = wire;
      return;
    }

    this.prepareSignupProof(wire.id, wire.step);
    this.syncBackSentinel(wire.step);

    if (await this.maybeRedirectToProvider(wire)) return;
    void this.maybeCompleteFlow(wire);
  }

  /**
   * History API (ADR 022): keep exactly one same-document entry — the
   * sentinel — on the stack while the current step supports
   * back-navigation, so the browser's back gesture fires `popstate`
   * (handled in `onPopState`) instead of leaving the page. Arming only
   * on the unarmed → armed transition means consecutive back-capable
   * steps (and re-renders of the same step, e.g. after a failed submit)
   * never grow the stack. Steps without a `kind: "back"` action retire
   * the sentinel — the next back press then navigates the host page
   * (leaves the flow), which is correct.
   *
   * `null` is a step with nothing to go back from: a preview, which takes no
   * entry and gives back one the flow took before it was switched on.
   */
  private syncBackSentinel(step: CreateFlow201Step | null): void {
    if (typeof window === "undefined") return;
    const hasBack = Boolean(step?.actions?.some((a) => a.kind === "back"));
    if (hasBack && !this.armed) {
      // Spread the host's state: vue-router (Nuxt) keeps `position` /
      // `back` / `forward` here and reads them on popstate. Replacing it
      // wholesale leaves the sentinel opaque to the host router.
      history.pushState({ ...history.state, zl: true }, "");
      this.armed = true;
    } else if (!hasBack && this.armed) {
      this.armed = false;
      // Only traverse while we still own the current entry. If the host
      // pushed its own entry after we armed, `history.back()` would pop
      // *that* one and trigger a host back-navigation the user never
      // asked for. Leaving a stale sentinel behind is the lesser evil —
      // same tradeoff as disconnect; the popstate handler skips stale
      // sentinels in one extra hop from either direction.
      if ((history.state as { zl?: boolean } | null)?.zl === true) {
        if (this.completing) {
          // A terminal step that navigates away: retire the sentinel in
          // place instead of traversing. `history.back()` fires `popstate`
          // in the host, and a host router that reloads on popstate would
          // re-read the session `maybeCompleteFlow` is about to establish
          // and act on it in a document that is already being replaced —
          // the console claim page spent its single-use challenge that way,
          // once here and once in the document it navigated to. The
          // retired entry stays on the stack under the destination (a
          // same-URL destination, like the claim page, replaces it); a back
          // press from there lands on the host page signed in, which is the
          // same stale-sentinel tradeoff as above, one hop at most.
          history.replaceState({ ...history.state, zl: false }, "");
        } else {
          this.ignoreNextPop = true;
          history.back();
        }
      }
    }
  }

  /**
   * Hand the browser to an identity provider.
   *
   * `step.redirect_url` is the engine's answer to `action: "sso"`: a full-page
   * navigation to the provider's authorization endpoint, which is the only way
   * the user can authenticate there. It is not a completion — the flow resumes
   * when the provider returns to the callback — so it is deliberately separate
   * from {@link maybeCompleteFlow} and emits its own event rather than
   * `zitadel-flow-complete`, which hosts treat as "signed in".
   *
   * Returns whether it navigated, so the caller can stop.
   */
  private async maybeRedirectToProvider(response: CreateFlow201): Promise<boolean> {
    const target = response.step.redirect_url;
    // A terminal step carries `redirect_url` too — the engine copies the
    // relying party's `redirect_uri` onto it when a sign-in completes
    // (`terminate()` in flow_state_machine.go). That is a finished sign-in,
    // not a trip to a provider, and it belongs to `maybeCompleteFlow`.
    if (!target || response.step.complete) return false;
    await emit(
      this,
      "zitadel-flow-redirect",
      { redirect_url: target, step: response.step },
      { waitForListeners: true },
    );
    if (typeof window === "undefined") return false;
    return this.navigateTo(target);
  }

  /**
   * Navigates the browser to `target` when it resolves to an `http:` or
   * `https:` URL against the document base; any other scheme (`javascript:`,
   * `data:`, …) is refused and reported through `zitadel-flow-error`.
   *
   * @param target - The server- or app-supplied URL to navigate to.
   * @returns Whether the browser was sent to `target`.
   */
  private navigateTo(target: string): boolean {
    let allowed = false;
    try {
      const { protocol } = new URL(target, document.baseURI);
      allowed = protocol === "http:" || protocol === "https:";
    } catch {
      allowed = false;
    }
    if (!allowed) {
      emit(this, "zitadel-flow-error", {
        message: "Refused to navigate: the target URL must use http or https.",
      });
      return false;
    }
    window.location.assign(target);
    return true;
  }

  /**
   * Acts on terminal flow steps. The wire surfaces two kinds of completion:
   *
   * - `step.complete === "redirect"` — navigate the browser to
   *   `response.redirect_uri` (OIDC/SAML `auth_request_id` resolved). This
   *   takes precedence over `post-sign-in-url`.
   * - `step.complete === "show"` — when `post-sign-in-url` is set, exchange
   *   the `handoff_token` for a session cookie and navigate to
   *   {@link postSignInTarget}.
   *
   * `zitadel-flow-complete` is always emitted so hosts with custom post-sign-in
   * flows can handle the handoff themselves when `post-sign-in-url` is omitted.
   */
  private async maybeCompleteFlow(response: CreateFlow201): Promise<void> {
    const behavior = response.step.complete;
    if (!behavior) return;

    await emit(
      this,
      "zitadel-flow-complete",
      {
        behavior,
        redirect_uri: response.redirect_uri,
        handoff_token: response.handoff_token,
        handoff_token_expires_at: response.handoff_token_expires_at,
      },
      { waitForListeners: true },
    );

    if (typeof window === "undefined") return;
    const handoffToken = response.handoff_token;
    if (behavior === "redirect" && response.redirect_uri) {
      const redirectUri = response.redirect_uri;
      // The answer to an authorization request carries a code that buys a
      // token only once the session it is bound to holds the sign-in, so the
      // handoff is exchanged before the browser leaves for the client. A
      // refusal carries no handoff and leaves at once. Any other redirect is
      // the host's own page, which takes the handoff from the event above.
      if (handoffToken && authRequestFromLocation()) {
        await this.exchangeThenNavigate(handoffToken, () => redirectUri);
        return;
      }
      this.navigateTo(redirectUri);
      return;
    }

    if (behavior === "show" && handoffToken && this.postSignInUrl) {
      await this.exchangeThenNavigate(handoffToken, () => this.postSignInTarget());
    }
  }

  /**
   * Exchanges the handoff for the session, then sends the browser to
   * `target`: always in that order, since the page it lands on, or the code
   * it carries there, is good only once the session holds the sign-in. A
   * failed exchange is reported and the browser stays. `target` is read after
   * the exchange.
   */
  private async exchangeThenNavigate(handoffToken: string, target: () => string): Promise<void> {
    this.loading = true;
    try {
      const { project: cfg, client } = resolveApi(
        this.project,
        this.projectAttrs,
        "<zitadel-login>",
      );
      await exchangeSession(client, cfg, { handoff_token: handoffToken });
      const destination = target();
      let leaves = false;
      try {
        leaves = leavesDocument(destination);
      } catch {
        leaves = false;
      }
      if (leaves) {
        SessionBroadcast.shared()?.announce("signed-in");
      } else {
        void Session.of(cfg).signIn();
      }
      this.navigateTo(destination);
    } catch (error) {
      this.handleTransportError(error);
    } finally {
      this.loading = false;
    }
  }

  /**
   * Where a completed sign-in sends the browser: back to the protected route
   * the server SDK's middleware sent it from (the page's `next` query
   * parameter), when that is a path on this origin, else `post-sign-in-url`.
   * Read at completion, not at mount: the flow keeps the page's query, and a
   * provider callback returns to the same URL (see {@link returnTargetFor}).
   */
  private postSignInTarget(): string {
    if (this.forcePostSignInUrl) return this.postSignInUrl;
    return returnPathFromLocation() ?? this.postSignInUrl;
  }

  private renderStep(step: CreateFlow201Step, engine: Liquid, sanitiser: Sanitiser): string {
    const tenantSource =
      typeof this.branding?.liquid_template === "string" && this.branding.liquid_template.length > 0
        ? this.branding.liquid_template
        : null;

    // `error.*` keys — the server's validation dialect
    // (`error.<field>_<rule>`, one key per violation, "; "-joined) —
    // localise via the catalog with generic per-rule fallbacks; anything
    // else stays verbatim.
    const rawErrors: FlowError[] = step.error
      ? (localiseFlowErrorKeys(step.error, {
          locale: this.resolveLocale(),
          language: this.resolveLanguage(),
          stepName: step.name ?? "",
          // Inline-routed keys downgrade to a banner message when the
          // step doesn't render their field — the inline outlet is the
          // only place the template shows them.
          fields: (step.fields ?? []).map((field) => field.name),
          // A length error names the bound the field carries, e.g. the
          // password policy's minimum.
          validations: Object.fromEntries(
            (step.fields ?? []).map((field) => [field.name, field.validation]),
          ),
        }) ?? [{ message: step.error }])
      : [];
    // A dismissed step error must not flicker back on the `loading`
    // re-render (the only step re-render while the user stays on this
    // step — it rebuilds the subtree anyway). While idle the array must
    // stay as-is: keystroke re-renders have to produce a byte-identical
    // string, and the imperatively removed alert stays removed.
    const errors: FlowError[] = this.loading && this.stepErrorDismissed ? [] : rawErrors;

    const fields = step.fields ?? [];
    const actions = step.actions ?? [];
    // Why the flow moved between sign-in and sign-up without being asked, on
    // the step right after the move. A host that sets the notice's text to ""
    // in `locales` opts out of it (`Translations.isHidden`). The plain key counts as
    // well as the variant shown: a built-in translation's variant would
    // otherwise outlive an English "".
    const translations = this.resolveTranslations();
    const notice =
      step.notice && !translations.isHidden(step.notice)
        ? stepNotice(step.notice, fields, this.resolveLocale())
        : undefined;
    // The application the visitor signs in to, when the flow answers an OAuth
    // client's authorization request.
    const client = this.response?.client ?? null;
    const context: LiquidContext = {
      step: {
        name: step.name,
        complete: step.complete,
        texts: stepTexts(step.texts ?? {}, fields, translations, client !== null),
      },
      fields,
      actions,
      gates: step.gates ?? {},
      sso_providers: step.sso_providers ?? [],
      // While submitting a passkey proof, `loading` re-renders the current
      // step before the server returns. Re-rendering the same challenge would
      // reconnect `<zl-passkey>` and start a second WebAuthn ceremony. A
      // preview renders none at all: the atom starts its ceremony on connect.
      challenge: this.loading || this.preview ? null : (step.challenge ?? null),
      identifier: step.identifier ?? null,
      consent: step.consent ?? null,
      client,
      messages:
        notice && !translations.isHidden(notice) ? [{ level: "info", text_key: notice }] : [],
      identity: this.deriveIdentity(),
      errors,
      branding: this.brandingForTemplate(),
      loading: this.loading,
      pending_action: this.pendingAction,
    };

    let raw: string;
    try {
      if (tenantSource) {
        const compiled =
          this.tenantTemplateCache?.source === tenantSource &&
          this.tenantTemplateCache.engine === engine
            ? this.tenantTemplateCache.template
            : engine.parse(tenantSource);
        this.tenantTemplateCache = { source: tenantSource, engine, template: compiled };
        raw = engine.renderSync(compiled, context);
      } else {
        raw = engine.renderFileSync(TEMPLATE_NAMES.default, context);
      }
    } catch (error) {
      console.error("[zitadel-login] Liquid render failed:", error);
      try {
        raw = engine.renderFileSync(TEMPLATE_NAMES.default, context);
      } catch {
        return `<zl-alert severity="error">We couldn't render this step.</zl-alert>`;
      }
    }

    const patched = patchMandatoryGates(raw, step, this.resolveLocale());
    return sanitiser.sanitise(patched);
  }

  /**
   * Build a `FlowIdentity` from the orchestrator's captured form values so
   * the signed-in template can greet the user by email without the API
   * having to round-trip identity claims. Email comes from the
   * identifier step; display name composes from `given_name` /
   * `family_name` when the register step ran.
   */
  private deriveIdentity(): FlowIdentity | null {
    const email = this.formValues.email?.trim();
    const given = this.formValues.given_name?.trim();
    const family = this.formValues.family_name?.trim();
    const display = [given, family].filter(Boolean).join(" ").trim();
    if (!email && !display) return null;
    return {
      ...(email ? { email_address: email } : {}),
      ...(display ? { display_name: display } : email ? { display_name: email } : {}),
    };
  }

  /** All rendered input atoms exposing the `formValue` contract. */
  private fieldAtoms(): FieldAtom[] {
    const root = this.shadowRoot;
    if (!root) return [];
    return Array.from(root.querySelectorAll<HTMLElement>("[name]")).filter(isFieldAtom);
  }

  private applyValuesToFields(): void {
    for (const atom of this.fieldAtoms()) {
      const name = atom.getAttribute("name");
      if (!name) continue;
      const next = this.formValues[name];
      if (next !== undefined && atom.formValue !== next) {
        atom.formValue = next;
      }
    }
  }

  /**
   * The validation error keys the current step's captured values earn, in the
   * server's own dialect: `error.<field>_required` for an empty required
   * field, `_min_length` / `_max_length` for a value outside the field's
   * declared bounds. Reads the live values through {@link captureFieldValues},
   * so autofill that skipped `input` events is both judged and kept when the
   * error rebuilds the step. The server checks the same rules again.
   */
  private fieldRuleErrors(): string[] {
    const values = this.captureFieldValues();
    return this.response ? fieldRuleErrorKeys(this.response.step, values) : [];
  }

  /**
   * Surface client-side field errors (keys from {@link fieldRuleErrors},
   * "; "-joined), so they flow through the same localisation and
   * inline/banner routing as a real backend rejection — no native browser
   * bubble. The same keys again are a no-op while their error still shows;
   * once the user edited it away they show it again, through
   * {@link errorRevision}.
   */
  private reportFieldErrors(keys: readonly string[]): void {
    if (!this.response) return;
    const errorKey = keys.join("; ");
    if (this.response.step.error === errorKey && !this.stepErrorDismissed) return;
    this.stepErrorDismissed = false;
    this.errorRevision += 1;
    this.response = {
      ...this.response,
      step: { ...this.response.step, error: errorKey },
    };
  }

  /**
   * Read every rendered field atom's live `formValue` (the getter reflects the
   * native control, so autofill that skipped `input` events is still seen)
   * and fold the values into `formValues`, which a step rebuild restores.
   * Tag-agnostic: every form-participating atom is read the same way.
   */
  private captureFieldValues(): Map<string, string> {
    const current = new Map<string, string>();
    for (const atom of this.fieldAtoms()) {
      const name = atom.getAttribute("name");
      if (name) current.set(name, atom.formValue);
    }
    if (current.size > 0) {
      this.formValues = { ...this.formValues, ...Object.fromEntries(current) };
    }
    return current;
  }

  /**
   * Snapshot the current step's field values straight from the rendered input
   * atoms through their uniform `formValue` contract. Tag-agnostic: every
   * form-participating atom is read the same way, so a new field type needs no
   * change here. Declared fields default to "" so the backend still runs its
   * required-checks and challenge dispatch instead of silently advancing on a
   * field-less payload. Captured values are folded into `formValues` for
   * cross-step identity (the signed-in greeting) and post-error restoration.
   */
  private collectSubmitFields(): SubmitFlowStepBodyFields {
    const current = this.captureFieldValues();
    const fields: SubmitFlowStepBodyFields = {};
    for (const f of this.response?.step.fields ?? []) {
      const value = current.get(f.name) ?? "";
      // A `checkbox` maps to a JSON `boolean` schema property. The atom carries
      // its value token when checked and "" when unchecked (native-checkbox
      // semantics), but the server validates the property as a real boolean and
      // rejects a string, so submit `true`/`false` rather than the token.
      if (f.type === "checkbox") {
        fields[f.name] = value !== "";
        continue;
      }
      // A `select` renders a closed `enum`. Its leading placeholder option
      // submits "" when the user picks nothing, but "" is not a member of the
      // enum, so sending it fails the server's enum validation (e.g.
      // create_user rejects with "no enum value matched"). Omit the field
      // unless the value is an actual enum member the schema allows — which
      // includes "" only when the schema explicitly lists it, so an
      // intentionally-allowed empty option is still sent. An omitted required
      // select still fails the server's required-check, surfacing a clearer
      // "required" error instead of an enum mismatch. Other fields keep the ""
      // default so required-checks and challenge dispatch still run.
      if (f.type === "select" && !isAllowedSelectValue(f, value)) continue;
      fields[f.name] = f.type === "date_time" ? localDateTimeToRfc3339(value) : value;
    }
    // The consent step has no fields: an allow names the granted scopes,
    // as a list, under `scopes`.
    const consent = this.consentChoice();
    if (consent) {
      fields[CONSENT_SCOPES_FIELD] = consent.formValue.split(" ").filter(Boolean);
    }
    return fields;
  }

  /**
   * True once the user retired the current step error by editing a field or
   * dismissing the alert. Deliberately NON-reactive: consulting reactive
   * state in `renderStep` would change its output string on the first
   * post-dismiss keystroke, and `unsafeHTML` would rebuild the whole step
   * subtree — wiping typed values (`hydrateStepAfterRender` only re-applies
   * them on response changes) and reconnecting atoms. Reset on every new
   * response; consulted only by the `loading` re-render, which rebuilds
   * anyway.
   */
  private stepErrorDismissed = false;

  /**
   * Bumped by every client-side error report that is not a no-op, whether its
   * keys are new or the same keys the user had edited away. The step markup
   * carries it, so `unsafeHTML`, which keeps a subtree whose markup is
   * unchanged, rebuilds the step and an error {@link clearStaleErrors} removed
   * comes back. With new keys the step would rebuild anyway, so the bump is
   * harmless there.
   */
  private errorRevision = 0;

  private handleAtomInput = (event: CustomEvent<ZlFieldInputDetail>): void => {
    if (!event.detail) return;
    const { name, value } = event.detail;
    if (!name) return;
    this.formValues = { ...this.formValues, [name]: value };
    this.syncFieldElementValue(name, value);
    this.clearStaleErrors(name);
    // The widget never broadcasts a password or one-time-code value through its
    // own events. It cannot hide the input from other scripts on the same page.
    const field = this.response?.step.fields?.find((candidate) => candidate.name === name);
    if (field !== undefined && isSecretField(field)) {
      return;
    }
    emit(this, "zitadel-flow-input", { name, value });
  };

  /**
   * `zl-change` from <zl-checkbox>/<zl-select>. Persist the atom's value into
   * `formValues` — mirroring `handleAtomInput` for text fields — so a later
   * step re-render (a validation error re-parses the template via `unsafeHTML`
   * and rebuilds the atoms) restores the selection/checked state through
   * `applyValuesToFields` instead of dropping back to the template default.
   * Reads the live `formValue` off the atom rather than the event's `value`
   * token, because an unchecked checkbox reports "" there but keeps its token
   * in the detail. Also clears stale errors on the edited field.
   */
  private handleAtomEdited = (event: CustomEvent<{ name?: string }>): void => {
    const atom = event.target;
    // The consent step's choice, named or not: every copy of it shows the
    // same grant, and allow follows it.
    if (atom instanceof HTMLElement && atom.localName === "zl-consent") {
      const edited = atom as ZlConsent;
      for (const copy of this.consentChoices()) {
        if (copy !== edited && copy.formValue !== edited.formValue) {
          copy.formValue = edited.formValue;
        }
      }
      this.syncConsentAllow();
    }
    const name = event.detail?.name;
    if (!name) return;
    if (atom instanceof HTMLElement && isFieldAtom(atom)) {
      this.formValues = { ...this.formValues, [name]: atom.formValue };
    }
    this.clearStaleErrors(name);
  };

  /** Explicit dismiss of the step-error alert (it removes itself). */
  private handleAlertDismiss = (event: Event): void => {
    const target = event.target as Element | null;
    if (target?.matches?.("zl-alert[data-zl-step-error]")) {
      this.stepErrorDismissed = true;
    }
  };

  /**
   * Retire the current step error after the user edits `fieldName`:
   * remove the form-level alert(s) and clear the edited field's inline
   * error — other fields' inline errors stay until they are edited.
   * Imperative on purpose; see {@link stepErrorDismissed}.
   */
  private clearStaleErrors(fieldName: string): void {
    if (!this.response?.step.error) return;
    const root = this.shadowRoot;
    if (!root) return;
    if (!this.stepErrorDismissed) {
      this.stepErrorDismissed = true;
      for (const alert of root.querySelectorAll("zl-alert[data-zl-step-error]")) {
        alert.remove();
      }
    }
    // Schema field names are free-form (dots, quotes, `x-…#…`), so match by
    // attribute value instead of interpolating into a CSS selector.
    for (const field of this.fieldAtoms() as (FieldAtom & {
      invalid?: boolean;
      error?: string;
    })[]) {
      if (field.getAttribute("name") !== fieldName || !field.invalid) continue;
      field.invalid = false;
      field.error = "";
    }
  }

  /** Mirror a value onto the matching rendered atom (used after atom events). */
  private syncFieldElementValue(name: string, value: string): void {
    for (const atom of this.fieldAtoms()) {
      if (atom.getAttribute("name") === name && atom.formValue !== value) {
        atom.formValue = value;
      }
    }
  }

  private handleAtomSubmit = (event: CustomEvent<ZlSubmitDetail>): void => {
    if (this.loading) return;
    void this.submit(event.detail?.action ?? null);
  };

  /**
   * A provider was chosen. `sso` is the reserved action the flow contract
   * defines for this, carrying the connection id the button reported.
   *
   * Nothing is released afterwards: submitting re-renders the step, which
   * replaces the provider atom outright, and a failed submit re-renders it
   * again with `loading` back to false — so the buttons come back enabled on
   * their own.
   */
  private handleSsoSelect = (event: CustomEvent<{ providerId?: string }>): void => {
    const providerId = event.detail?.providerId;
    if (this.loading || !providerId) return;
    void this.submit(SSO_ACTION, undefined, providerId);
  };

  /** Secondary navigation rows (`data-action` on `.zl-card-nav__link`). */
  private handleDelegatedAction = (event: Event): void => {
    const target = (event.target as HTMLElement | null)?.closest<HTMLElement>("[data-action]");
    if (!target || target.closest("zl-button")) return;
    const action = target.getAttribute("data-action");
    if (!action) return;
    // An ignored click still must not follow href="#" and change history.
    event.preventDefault();
    if (this.loading) return;
    void this.submit(action);
  };

  /**
   * Keeps a preview where it is: a followed link would take the operator's page
   * along, or with a middle click open another. An atom renders its link in a
   * shadow root of its own, so the event's path is searched rather than its
   * target.
   */
  private handlePreviewLink = (event: Event): void => {
    if (!this.preview) return;
    const path = event.composedPath();
    const inside = path.slice(0, path.indexOf(this.renderRoot)) as Element[];
    if (inside.some((node) => node.localName === "a")) event.preventDefault();
  };

  private handleFormSubmit = (event: SubmitEvent): void => {
    // Always intercept: we own the submit cycle. Without this the page would
    // navigate to whatever `action` URL the form has (none) and lose state.
    event.preventDefault();
    // Before the required-field gate: a preview shows the state it was asked
    // for, not the one Enter would produce.
    if (this.loading || this.preview) return;
    // This is the sole submit path for the primary action (submit-type
    // <zl-button> and Enter both drive `form.requestSubmit()`; the button no
    // longer emits a parallel `zl-submit`). Enforce the step's required fields
    // here and surface a styled, localised error instead of submitting an
    // empty required value for the server to reject. Secondary actions (back,
    // skip, passkey…) arrive via `zl-submit` → `handleAtomSubmit`, so they are
    // never gated.
    const ruleErrors = this.fieldRuleErrors();
    if (ruleErrors.length > 0) {
      this.reportFieldErrors(ruleErrors);
      return;
    }
    // `submitter` is the button that triggered the submit. When the user
    // pressed Enter inside a `<zl-field>`, the field calls
    // `form.requestSubmit()` with no submitter, so we fall back to the first
    // primary `<zl-button>`'s action (the step's primary action).
    const submitter = event.submitter as HTMLElement | null;
    const explicit = submitter?.getAttribute?.("action") ?? null;
    const action = explicit ?? this.findPrimaryAction();
    // Enter reaches here past a disabled allow: granting no API scope is a
    // deny, and the server refuses it as an allow. The visitor is taken to
    // the choice, which says why, rather than left with a key that did
    // nothing.
    const consent = this.consentChoice();
    if (action === "accept" && consent?.allowsGrant === false) {
      void consent.showChoice();
      return;
    }
    void this.submit(action);
  };

  /**
   * Handle a successful WebAuthn ceremony. Auto-submit with the proof
   * as `challenge_response` so the flow advances without extra user
   * interaction — the ceremony IS the factor verification (ADR 013).
   */
  private handlePasskeyResult = (
    event: CustomEvent<{ challenge_id: string; method: string; proof: Record<string, unknown> }>,
  ): void => {
    if (this.loading) return;
    const { challenge_id, method, proof } = event.detail;
    void this.submit(method, {
      challenge_id,
      method,
      proof,
    });
  };

  /**
   * Handle a WebAuthn ceremony error. Re-render the current step with
   * an error message so the user sees feedback and can retry or skip.
   *
   * Guard: if the step already carries the same error key, skip the update.
   * Mutating `this.response` triggers `unsafeHTML` to replace the DOM tree,
   * which reconnects a fresh `<zl-passkey>` that immediately re-starts the
   * ceremony — creating an infinite loop. The guard breaks the cycle.
   *
   * We also strip the `challenge` from the step so the template does not
   * render a new `<zl-passkey>` on re-render. Without this, the first
   * cancel would trigger a second ceremony (the guard prevents a third).
   */
  private handlePasskeyError = (
    event: CustomEvent<{
      challenge_id: string;
      error: string;
      aborted: boolean;
      timed_out?: boolean;
    }>,
  ): void => {
    if (!this.response) return;
    const { error: message, aborted, timed_out: timedOut } = event.detail;
    const errorKey = timedOut
      ? "error.passkey_timeout"
      : aborted
        ? "error.passkey_cancelled"
        : "error.passkey_failed";
    if (this.response.step.error === errorKey) return;
    // This path replaces the response without going through applyResponse;
    // the fresh error must not start life dismissed.
    this.stepErrorDismissed = false;
    const { challenge: _dropped, ...stepWithoutChallenge } = this.response.step;
    this.response = {
      ...this.response,
      step: { ...stepWithoutChallenge, error: errorKey },
    };
    console.warn(
      `[zitadel-login] passkey ceremony ${timedOut ? "timed out" : aborted ? "cancelled" : "failed"}: ${message}`,
    );
  };

  private findPrimaryAction(): string | null {
    const root = this.shadowRoot;
    if (!root) return null;
    const primary =
      root.querySelector('zl-button[hierarchy="primary"][type="submit"]') ??
      root.querySelector('zl-button[hierarchy="primary"]');
    return primary?.getAttribute("action") || null;
  }

  /**
   * On the initial paint, only a field earns focus: script-moved focus with
   * no prior interaction matches `:focus-visible`, so autofocusing a button
   * on a field-less step (passkey-first) paints a ring that reads as a
   * pre-selected state. Step swaps keep button focus — there the browser
   * derives the modality from the user's actual input.
   */
  private moveFocusToFirstField(fieldsOnly = false): void {
    const root = this.shadowRoot;
    if (!root) return;
    // The consent step puts focus on what is asked, never on a button: the
    // Enter that sent the password must not also be the one that lets a
    // client in. `<zl-consent>` takes the focus on its summary.
    const consent = root.querySelector<HTMLElement>("zl-consent");
    if (consent) {
      if (!fieldsOnly) consent.focus();
      return;
    }
    const focusables = fieldsOnly
      ? this.fieldAtoms()
      : Array.from(
          root.querySelectorAll<HTMLElement>("zl-field, zl-select, zl-checkbox, zl-button"),
        );
    const target = focusables.find(
      (el) =>
        !el.hasAttribute("disabled") &&
        !el.hasAttribute("hidden") &&
        el.getAttribute("type") !== "hidden",
    );
    target?.focus();
  }

  private signupSolve?: AbortController;
  private signupProof?: { id: string; proof: string };
  /** The check a passkey sign-up solves while its ceremony runs, by the ceremony's id. */
  private signupPrepare?: { ceremony: string; controller: AbortController; done: Promise<void> };
  /** The ceremony whose attestation {@link signupProof} is for. */
  private signupCeremony?: string;

  /**
   * Solve a passkey sign-up's check while its ceremony runs, so the proof is
   * ready before the authenticator stores a passkey. The step announces the
   * gate; its challenge comes with a step GET, as for a password sign-up. A
   * check that fails first takes the ceremony off the step, which stops it:
   * nobody is left holding a passkey for an account that was never made. The
   * browser's prompt is not held back for any of it.
   */
  private prepareSignupProof(flowId: string, step: CreateFlow201["step"]): void {
    // Every response passes here, and one a host resumed from its own render
    // may carry no `gates` at all: that is a step without a check.
    const gates = step.gates as CreateFlow201["step"]["gates"] | undefined;
    const ceremony = gates?.signup_pow ? step.challenge?.challenge_id : undefined;
    if (this.signupPrepare && this.signupPrepare.ceremony !== ceremony) {
      this.signupPrepare.controller.abort();
      this.signupPrepare = undefined;
    }
    if (ceremony === undefined || this.signupPrepare) return;
    if (this.signupCeremony === ceremony && this.signupProof) return;
    const controller = new AbortController();
    const prepare = async (): Promise<void> => {
      const { project: cfg, client } = resolveApi(
        this.project,
        this.projectAttrs,
        "<zitadel-login>",
      );
      const fresh = await getCurrentStep(client, cfg, flowId);
      stopIfAborted(controller.signal);
      // A flow that moved on, or a server that stopped asking, needs no proof.
      const gate = fresh.step.name === step.name ? fresh.step.gates.signup_pow : undefined;
      if (!gate) return;
      if (gate.provider !== "zitadel_pow" || gate.kind !== "captcha" || !gate.challenge) {
        throw new Error("Signup check is unavailable. Refresh and try again.");
      }
      if (this.signupProof?.id !== gate.challenge.challenge_id) {
        const proof = await solveSignupPow(gate.challenge, controller.signal);
        this.signupProof = { id: gate.challenge.challenge_id, proof };
      }
      this.signupCeremony = ceremony;
    };
    const done = prepare()
      .catch(async (error: unknown) => {
        if (controller.signal.aborted) return;
        // An attestation already on its way runs the check itself and reports.
        if (this.loading || this.response?.step.challenge?.challenge_id !== ceremony) return;
        if (await this.restartIfRequired(error)) return;
        await this.keepSignupForm(error, true);
      })
      .finally(() => {
        if (this.signupPrepare?.controller === controller) this.signupPrepare = undefined;
      });
    this.signupPrepare = { ceremony, controller, done };
  }

  /** Settles when the submit in flight ends, so a back gesture can wait out a stopped sign-up check. */
  private submitted: Promise<void> = Promise.resolve();

  private async submit(
    action: string | null,
    challengeResponse?: SubmitFlowStepBodyChallengeResponse,
    ssoProviderId?: string,
  ): Promise<void> {
    // Every other entry point (actions, back, passkey proofs) lands here, so
    // this one check keeps a preview from ever writing to the flow.
    if (!this.response || this.loading || this.preview) return;
    const shown = this.response;
    const { id, session_token } = shown;
    this.pendingAction = action ?? "submit";
    this.loading = true;
    let settle = () => {};
    this.submitted = new Promise((resolve) => (settle = resolve));
    // From the step GET to the solved proof: a failure there keeps the form.
    let checking = false;
    try {
      // Only send field values the current step defines. `formValues` carries
      // state across steps (e.g. email for the signed-in greeting), but
      // collectSubmitFields keys off the step's declared fields, so a step
      // without fields yields an empty map and never leaks prior values.
      const fields = this.collectSubmitFields();
      // The engine may send the user to their provider to sign in again
      // before it issues a passkey registration's challenge. A page URL over
      // the field's limit is left out: it would get the whole submit refused.
      const reauthTarget =
        !challengeResponse &&
        shown.step.actions.find((a) => a.name === (action ?? "submit"))?.kind === "passkey_register"
          ? returnTargetFor(id)
          : undefined;
      const body: SubmitFlowStepBody = {
        session_token,
        action: action ?? "submit",
        fields,
        ...(challengeResponse ? { challenge_response: challengeResponse } : {}),
        // The page the callback brings the browser back to; the engine
        // refuses a target on another origin.
        ...(ssoProviderId
          ? { sso_provider_id: ssoProviderId, return_target: returnTargetFor(id) }
          : {}),
        ...(reauthTarget && reauthTarget.length <= 2048 ? { return_target: reauthTarget } : {}),
      };
      const { project: cfg, client } = resolveApi(
        this.project,
        this.projectAttrs,
        "<zitadel-login>",
      );
      // A password sign-up spends its proof on the step's submit, a passkey
      // sign-up on the attestation. Only the step carrying the ceremony says
      // whether it creates a user, so its proof is solved while the ceremony
      // runs (`prepareSignupProof`) and is ready here.
      const signingUp =
        this.response.step.actions.find((a) => a.name === body.action)?.kind === "submit" ||
        challengeResponse?.method === "passkey_register";
      let wire: CreateFlow201 | undefined;
      if (signingUp && this.response.step.gates.signup_pow) {
        const controller = new AbortController();
        this.signupSolve = controller;
        checking = true;
        let prepared: string | undefined;
        if (challengeResponse) {
          // A check still running when the ceremony ends is waited out.
          await this.signupPrepare?.done;
          stopIfAborted(controller.signal);
          if (this.signupCeremony === challengeResponse.challenge_id) {
            prepared = this.signupProof?.proof;
            // Sent once: a later attestation of this ceremony asks again.
            this.signupCeremony = undefined;
          }
        }
        // Refresh before solving: a previous attempt may have spent its proof,
        // or the person may have left the password form open past its expiry.
        // Keep the entered fields; GET only refreshes the server-owned gate.
        // An attestation holding the proof solved during its ceremony needs
        // neither.
        const fresh = prepared === undefined ? await getCurrentStep(client, cfg, id) : shown;
        stopIfAborted(controller.signal);
        if (prepared !== undefined) {
          body.gate_proofs = { signup_pow: prepared };
        } else if (fresh.step.name !== this.response.step.name) {
          // The flow moved on without this submit: show where it is.
          wire = fresh;
        } else {
          // A server that stopped asking for a proof (a rollback) takes the
          // submit without one.
          const gate = fresh.step.gates.signup_pow;
          if (gate) {
            if (gate.provider !== "zitadel_pow" || gate.kind !== "captcha" || !gate.challenge) {
              throw new Error("Signup check is unavailable. Refresh and try again.");
            }
            if (this.signupProof?.id !== gate.challenge.challenge_id) {
              this.signupProof = {
                id: gate.challenge.challenge_id,
                proof: await solveSignupPow(gate.challenge, controller.signal),
              };
            }
            body.gate_proofs = { signup_pow: this.signupProof.proof };
          }
          // The last moment a back gesture can stop the sign-up.
          stopIfAborted(controller.signal);
          // The fields stay editable during the check: send what they show now.
          body.fields = this.collectSubmitFields();
        }
        checking = false;
      }
      wire ??= await apiSubmitStep(client, cfg, id, body);
      void this.applyResponse(wire);
      emit(this, "zitadel-flow-step", { step: wire.step });
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") {
        // Only the step this attestation answered: a response that replaced
        // it keeps its own ceremony.
        if (challengeResponse && this.response === shown) this.holdCeremony();
        return;
      }
      if (await this.restartIfRequired(error)) return;
      const refused =
        error instanceof FlowProofInvalidError || error instanceof FlowRateLimitedError;
      // A dropped connection or a server fault during the check can pass on a
      // retry; a 4xx such as a flow that is gone cannot.
      const failed = checking && !(error instanceof HttpClientError);
      if (this.response && (refused || failed)) {
        await this.keepSignupForm(error, challengeResponse !== undefined);
        return;
      }
      // The server refused the grant, which leaves its consent step standing:
      // say why on it, and the visitor chooses again or denies.
      if (error instanceof FlowConsentScopesInvalidError && this.response?.step.consent) {
        await this.keepConsentStep(error);
        return;
      }
      this.handleTransportError(error);
    } finally {
      this.signupSolve = undefined;
      this.pendingAction = null;
      this.loading = false;
      settle();
    }
    // Preview switched on while this submit was in flight: show the step it
    // landed on in the chosen state.
    if (this.preview) this.applyPreviewState();
  }

  /**
   * Keep the sign-up form and its values for a retry after its check failed
   * or the server refused the proof, with a message from the locale catalog.
   * A refused proof is dropped and the step refreshed, so a step rendered
   * without the gate, by a server from before it, carries it on the retry.
   * After a passkey sign-up's attestation the step comes back without its
   * ceremony, for the reason {@link holdCeremony} gives.
   */
  private async keepSignupForm(error: unknown, ceremony = false): Promise<void> {
    const current = this.response;
    if (!current) return;
    console.warn("[zitadel-login] signup check failed:", error);
    const key =
      error instanceof FlowRateLimitedError
        ? "error.signup_rate_limited"
        : globalThis.crypto?.subtle
          ? "error.signup_check_failed"
          : "error.signup_secure_connection";
    let base = current;
    if (error instanceof FlowProofInvalidError) {
      this.signupProof = undefined;
      try {
        const { project: cfg, client } = resolveApi(
          this.project,
          this.projectAttrs,
          "<zitadel-login>",
        );
        const fresh = await getCurrentStep(client, cfg, current.id);
        if (fresh.step.name === current.step.name) base = fresh;
      } catch {
        // The retry refreshes the step again before it solves.
      }
    }
    const step = { ...base.step, error: key };
    if (ceremony) delete step.challenge;
    await this.applyResponse({ ...base, step });
    emit(this, "zitadel-flow-error", { message: this.resolveLocale()[key] ?? key });
  }

  /**
   * Keep the consent step the server refused a grant on
   * (`flow.consent_scopes_invalid`), with the reason as its error. The
   * visitor's choice stays as it was.
   */
  private async keepConsentStep(error: unknown): Promise<void> {
    const current = this.response;
    if (!current) return;
    console.warn("[zitadel-login] consent grant refused:", error);
    const key = "error.consent_scopes_invalid";
    await this.applyResponse({ ...current, step: { ...current.step, error: key } });
    emit(this, "zitadel-flow-error", { message: this.resolveLocale()[key] ?? key });
  }

  /**
   * Drop the ceremony from the step a stopped or refused attestation left:
   * rendered again, it would mount a fresh `<zl-passkey>` that starts the
   * ceremony unasked. Picking the passkey again resumes the server's pending
   * ceremony.
   */
  private holdCeremony(): void {
    if (!this.response?.step.challenge) return;
    const { challenge: _dropped, ...step } = this.response.step;
    this.response = { ...this.response, step };
  }

  /**
   * Submit the step's back action. During a sign-up check it stops the check
   * first, so the account the person is leaving is not created; once the
   * check's submit has been sent, it finishes and decides where the flow is.
   */
  private async goBack(action: string): Promise<void> {
    if (this.signupSolve) {
      const step = this.response?.step.name;
      this.signupSolve.abort();
      await this.submitted;
      if (this.response?.step.name !== step) return;
    }
    await this.submit(action);
  }

  /**
   * Handle the browser's back/forward gesture (ADR 022). When `popstate`
   * fires:
   *
   * - **Self-initiated** (`ignoreNextPop`) → `applyResponse` is retiring
   *   the sentinel; ignore.
   * - **Back press while armed** → the browser consumed the sentinel.
   *   Re-arm it immediately — so the stack shape is identical on every
   *   step and repeated presses behave the same at any flow depth — then
   *   submit the step's `kind: "back"` action.
   * - **Landing on the sentinel while armed** → the host page pushed an
   *   entry above the sentinel (e.g. an in-page `#anchor` click) and the
   *   user backed out of it. They are back where the widget expects them
   *   — not asking the flow to go back; do nothing.
   * - **Forward press onto a retired sentinel** (it survives as a forward
   *   entry after `history.back()`) → bounce back: flow state is
   *   server-authoritative, the browser cannot skip ahead
   *   (ADR 022 §Edge cases).
   * - Anything else is host-page traversal — leave the browser alone.
   */
  private onPopState(event: PopStateEvent): void {
    if (this.ignoreNextPop) {
      this.ignoreNextPop = false;
      return;
    }

    if (this.armed) {
      if ((event.state as { zl?: boolean } | null)?.zl === true) {
        // Traversal landed ON the sentinel from an entry above it that the
        // host page created after we armed. Position is as expected; the
        // gesture was aimed at the host entry, not the flow.
        return;
      }
      // Back press: the browser popped the sentinel.
      this.armed = false;
      const backAction = this.response?.step?.actions?.find((a) => a.kind === "back");
      if (backAction) {
        history.pushState({ zl: true }, "");
        this.armed = true;
        void this.goBack(backAction.name);
      }
      return;
    }

    if ((event.state as { zl?: boolean } | null)?.zl === true) {
      this.ignoreNextPop = true;
      history.back();
    }
  }

  private handleTransportError(error: unknown): void {
    this.startupError = this.reportError(error);
  }

  /**
   * The words for an error the visitor can act on, in their language, or
   * `undefined` to show what the server said. The server's own message for a
   * sign-in link that is not this browser's to use says what happened; the
   * visitor also needs to know what to do next.
   */
  private knownErrorText(error: unknown): string | undefined {
    const key = KNOWN_ERROR_TEXT_KEYS[apiErrorCode(error) ?? ""];
    return key ? this.resolveLocale()[key] : undefined;
  }

  /**
   * Logs an error and announces it with `zitadel-flow-error`.
   *
   * @param error - What was thrown.
   * @returns The message shown for it.
   */
  private reportError(error: unknown): string {
    const message = this.knownErrorText(error) ?? errorMessage(error);
    console.error("[zitadel-login]", error);
    emit(this, "zitadel-flow-error", { message });
    return message;
  }
}

/**
 * The message shown for an error. For API rejections it prefers the server's
 * error-envelope message (such as which origins a project allows) over the
 * generic "POST … returned N".
 *
 * @param error - What was thrown.
 * @returns The message.
 */
function errorMessage(error: unknown): string {
  return error instanceof ApiError
    ? apiErrorMessage(error)
    : error instanceof Error
      ? error.message
      : "Unexpected error contacting the Flow API.";
}

/**
 * What a `date_time` field submits: `datetime-local` yields local time with no
 * offset (`2026-11-03T12:00`), which the server's `date-time` format refuses.
 * An empty or unparsable value goes as it is, for the server to judge.
 */
function localDateTimeToRfc3339(value: string): string {
  const parsed = new Date(value);
  return value === "" || Number.isNaN(parsed.getTime()) ? value : parsed.toISOString();
}

/**
 * What a `date_time` field shows for a value the server prefills: an RFC 3339
 * timestamp is no valid `datetime-local` value, so the browser would blank it
 * and the next submit would clear it. Anything else goes as it is.
 */
function rfc3339ToLocalDateTime(value: string): string {
  const parsed = new Date(value);
  if (!/(?:Z|[+-]\d{2}:\d{2})$/i.test(value) || Number.isNaN(parsed.getTime())) return value;
  const shifted = new Date(parsed.getTime() - parsed.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, -1);
}

/**
 * Whether `value` is a member of a select field's closed `enum`. A select
 * with no explicit enum has no submittable value, so this returns `false`
 * and the caller omits the field. Because the enum never contains "" unless
 * the schema deliberately lists it, an untouched placeholder ("") is omitted
 * rather than sent and rejected by the server's enum validation.
 */
function isAllowedSelectValue(field: CreateFlow201StepFieldsItem, value: string): boolean {
  return field.validation?.enum?.includes(value) ?? false;
}

/** Every state {@link ZitadelLogin.previewState} can show a step in, in order. */
export const LOGIN_PREVIEW_STATES = [
  "default",
  "validation_error",
  "submission_error",
  "loading",
  "success",
] as const;
export type LoginPreviewState = (typeof LOGIN_PREVIEW_STATES)[number];

/**
 * The states that show `step` differently from `default`, for a surface that
 * offers them. `validation_error` needs a required field to flag; a step
 * without one renders it as `default`.
 */
export function loginPreviewStatesFor(step: CreateFlow201Step): LoginPreviewState[] {
  const flaggable = fieldRuleErrorKeys(step, new Map()).length > 0;
  return LOGIN_PREVIEW_STATES.filter((state) => state !== "validation_error" || flaggable);
}

/** The response {@link ZitadelLogin.previewState} shows for the served one. */
function previewResponse(
  base: CreateFlow201,
  state: LoginPreviewState | "",
  successStep: string,
): CreateFlow201 {
  if (state === "" || state === "default" || state === "loading") return base;
  if (state === "success") {
    // The terminal step carries no fields or actions, so its name is all a
    // client-side stand-in needs: the texts follow the server's
    // `<step>.title` / `<step>.description` convention.
    return {
      ...base,
      step: {
        name: successStep,
        texts: {
          title_key: `${successStep}.title`,
          description_key: `${successStep}.description`,
        },
        complete: "show",
        fields: [],
        actions: [],
        gates: {},
      },
    };
  }
  // Step errors in the dialect the template already routes:
  // `error.<field>_required` per required field (what the server answers an
  // empty submit with), or the catalog's form-level failure, which paints the
  // banner.
  const error =
    state === "validation_error"
      ? fieldRuleErrorKeys(base.step, new Map()).join("; ")
      : "error.sign_in_server";
  return { ...base, step: { ...base.step, error } };
}

/**
 * The error keys `values` earn against `step`'s required fields and length
 * bounds. Length counts code points, as the server does; an empty value is
 * judged only by `required`, and a checkbox only by whether the schema pins
 * it to `const: true`, since the server applies no string rules to a boolean.
 */
function fieldRuleErrorKeys(
  step: CreateFlow201Step,
  values: ReadonlyMap<string, string>,
): string[] {
  return (step.fields ?? []).flatMap((field) => {
    if (field.type === "checkbox") {
      const unticked = field.validation?.const === true && !values.get(field.name);
      return unticked ? [`error.${field.name}_required`] : [];
    }
    const value = values.get(field.name) ?? "";
    if (value === "") return field.required ? [`error.${field.name}_required`] : [];
    // A password is measured after NFC normalization, as the server and
    // its password policy measure it.
    const measured = field.type === "password" ? value.normalize("NFC") : value;
    const length = Array.from(measured).length;
    const { min_length: min, max_length: max } = field.validation ?? {};
    if (min && length < min) return [`error.${field.name}_min_length`];
    if (max && length > max) return [`error.${field.name}_max_length`];
    return [];
  });
}

/**
 * Whether a terminal step ends in a navigation rather than a screen: a
 * `redirect` with a URI, or a `show` whose handoff the widget exchanges before
 * sending the browser to `post-sign-in-url`. A `show` without a
 * `post-sign-in-url` is the host handling the handoff itself, and that screen
 * is the flow's own last word — it still renders.
 */
function navigatesOnComplete(wire: CreateFlow201, postSignInUrl: string | undefined): boolean {
  // A non-terminal step carrying `redirect_url` hands the browser to an
  // identity provider mid-flow — the flow is not finished, but this document
  // is leaving, so the step must not paint either.
  if (wire.step.redirect_url && !wire.step.complete) return true;
  const behavior = wire.step.complete;
  if (behavior === "redirect") return Boolean(wire.redirect_uri);
  if (behavior === "show") return Boolean(wire.handoff_token && postSignInUrl);
  return false;
}

function collectInitialValues(step: CreateFlow201Step): Record<string, string> {
  const values: Record<string, string> = {};
  if (!step.fields) return values;
  for (const field of step.fields) {
    const value = typeof field.value === "string" ? field.value : "";
    values[field.name] = field.type === "date_time" ? rfc3339ToLocalDateTime(value) : value;
  }
  return values;
}

declare global {
  interface HTMLElementTagNameMap {
    "zitadel-login": ZitadelLogin;
  }
}
