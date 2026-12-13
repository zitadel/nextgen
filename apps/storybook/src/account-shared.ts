import { setupMockHandlers } from "@zitadel/api-mock";
import { delay, http, HttpResponse, type HttpHandler } from "msw";

import { waitFor } from "./orchestrator-shared.js";

/** The signed-in user's identifier, shared by every account story. */
export const STORY_IDENTIFIER = "qwertz@acme.com";

/**
 * One entry of the signed-in user's session list.
 *
 * @param id - The session's id.
 * @param userAgent - The browser the session runs in.
 * @param ip - The address the session signed in from.
 * @returns The session as the sessions endpoint lists it.
 */
export function storySession(id: string, userAgent: string, ip: string) {
  return {
    session_id: id,
    project_id: "storybook",
    state: "active",
    factors: [],
    user_agent: { user_agent: userAgent, ip },
    created_at: "2026-12-01T09:30:00Z",
    expires_at: "2027-01-01T09:30:00Z",
  };
}

/**
 * A read that never answers, so the section stays in its loading state.
 *
 * @param path - The endpoint to hold, as an msw path.
 * @returns The handler that waits forever.
 */
export function pendingRead(path: string): HttpHandler {
  return http.get(path, async () => {
    await delay("infinite");
    return HttpResponse.json({});
  });
}

/**
 * A read the server refuses with a 500, so the section shows its error state.
 *
 * @param path - The endpoint to refuse, as an msw path.
 * @returns The handler that answers 500.
 */
export function failingRead(path: string): HttpHandler {
  return http.get(path, () => {
    return HttpResponse.json({ code: "internal" }, { status: 500 });
  });
}

/** The account endpoints the sections read, which the api-mock does not serve itself. */
export const accountHandlers: HttpHandler[] = [
  http.get("*/users/me/schema", () => {
    return HttpResponse.json({
      id: "sch_story",
      schema: {
        required: ["email"],
        properties: {
          email: { type: "string", format: "email" },
          givenName: { type: "string" },
          plan: { type: "string", enum: ["free", "pro"] },
          newsletter: { type: "boolean" },
          employeeNumber: { type: "string", readOnly: true },
        },
      },
      metadata: {},
    });
  }),
  http.get("*/users/me", () => {
    return HttpResponse.json({
      id: "user_story",
      schema: "sch_story",
      attributes: {
        email: STORY_IDENTIFIER,
        givenName: "Ada",
        plan: "free",
        newsletter: true,
        employeeNumber: "E-1815",
      },
      metadata: {},
    });
  }),
  http.get("*/users/me/consents", () => {
    return HttpResponse.json({
      consents: [
        {
          id: "consent_story",
          client_id: "https://notes.example.com/client.json",
          scopes: ["openid", "profile", "user.read"],
          declined_scopes: [],
          created_at: "2026-11-20T10:00:00Z",
          updated_at: "2026-11-20T10:00:00Z",
          expires_at: "2027-02-18T10:00:00Z",
        },
        {
          id: "consent_story_calendar",
          client_id: "https://calendar.example.com/client.json",
          scopes: ["openid", "email"],
          declined_scopes: [],
          created_at: "2026-11-28T16:40:00Z",
          updated_at: "2026-11-28T16:40:00Z",
          expires_at: "2027-02-26T16:40:00Z",
        },
      ],
    });
  }),
  http.get("*/users/me/identity_links", () => {
    return HttpResponse.json({
      identity_links: [
        { id: "idl_story", connection_id: "google", created_at: "2026-10-12T14:05:00Z" },
        { id: "idl_story_github", connection_id: "github", created_at: "2026-11-02T09:12:00Z" },
      ],
    });
  }),
  http.get("*/users/me/passkeys", () => {
    return HttpResponse.json({
      passkeys: [
        { id: "upk_story", name: "Work laptop", created_at: "2026-10-12T14:05:00Z" },
        { id: "upk_story_phone", name: "Personal phone", created_at: "2026-11-15T07:48:00Z" },
      ],
    });
  }),
  http.get("*/users/me/password", () => {
    return HttpResponse.json({ set_at: "2026-11-01T08:00:00Z", enabled: true });
  }),
  http.get("*/users/me/sessions", () => {
    return HttpResponse.json({
      sessions: [
        storySession("sess_story", "Mozilla/5.0 (Macintosh) Firefox/140.0", "203.0.113.7"),
        storySession("sess_phone", "Mozilla/5.0 (iPhone) Safari/605.1.15", "198.51.100.23"),
      ],
    });
  }),
  http.patch("*/users/me", () => {
    return HttpResponse.json({
      id: "user_story",
      schema: "sch_story",
      attributes: {},
      metadata: {},
    });
  }),
  http.put("*/users/me/password", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/sessions/sess_phone", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/identity_links/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/consents", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/consents/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me/passkeys/:id", () => {
    return new HttpResponse(null, { status: 204 });
  }),
  http.delete("*/users/me", () => {
    return new HttpResponse(null, { status: 204 });
  }),
];

/**
 * The `parameters` of a mock-backed account story: the given overrides first, so they win over the
 * default account endpoints and the api-mock.
 *
 * @param overrides - The handlers that replace one endpoint for this story.
 * @returns The `parameters` object with the `msw` handlers in order.
 */
export function accountParameters(...overrides: HttpHandler[]) {
  return {
    msw: { handlers: [...overrides, ...accountHandlers, ...setupMockHandlers().handlers] },
  };
}

/**
 * Clicks an element inside the shadow root of an account element, once it is drawn.
 *
 * @param canvasElement - The story's root element.
 * @param host - The tag of the account element that holds the target.
 * @param selector - The selector of the target inside that element's shadow root.
 * @returns A promise that resolves once the click is dispatched.
 * @throws {Error} When the target is not drawn within the wait limit.
 */
export async function clickIn(
  canvasElement: HTMLElement,
  host: string,
  selector: string,
): Promise<void> {
  const target = await waitFor(() => {
    return canvasElement.querySelector(host)?.shadowRoot?.querySelector<HTMLElement>(selector);
  });
  target.click();
}

/**
 * Types the deletion phrase into the confirmation field of `<zitadel-my-deletion>`, reading the
 * phrase from the field's label so the story works in every language.
 *
 * @param canvasElement - The story's root element.
 * @returns A promise that resolves once the phrase is typed.
 * @throws {Error} When the confirmation field is not drawn within the wait limit.
 */
export async function typeDeletionPhrase(canvasElement: HTMLElement): Promise<void> {
  const field = await waitFor(() => {
    return canvasElement
      .querySelector("zitadel-my-deletion")
      ?.shadowRoot?.querySelector<HTMLElement>("[data-phrase]");
  });
  const phrase = /["„](.+?)["“]/.exec(field.getAttribute("label") ?? "")?.[1] ?? "";
  const input = await waitFor(() => field.shadowRoot?.querySelector<HTMLInputElement>("input"));
  input.value = phrase;
  input.dispatchEvent(new Event("input", { bubbles: true, composed: true }));
  input.dispatchEvent(new Event("change", { bubbles: true, composed: true }));
}
