/**
 * `{% mandatory_gates %}` runtime patcher.
 *
 * Per `docs/design/branding/validator.md` §Runtime safety net, after the
 * template finishes rendering this appends:
 *   - any required `fields[*]` with no field atom of that name, and
 *   - the step's primary action as a `<zl-button>`, if none was rendered.
 * It does not append gate consumers.
 *
 * On the consent step it also puts back the summary of what is asked
 * (`<zl-consent>`), when the template rendered none: before the template's
 * first button and not at the marker, which bundled templates place after
 * the actions. Every summary shows the step's own client, hosts, warning,
 * API and `choices`, whatever the template put there: nobody is asked to
 * allow a client they are not shown, or grants a scope they were not shown
 * as ticked. Words the template left out are filled in.
 *
 * Implementation: the LiquidJS `{% mandatory_gates %}` tag emits a unique
 * marker comment. After Liquid renders, this patcher parses the produced
 * HTML into a `<template>`, builds any missing atoms as real DOM elements,
 * replaces the marker with them, and serialises back to a string.
 *
 * Building elements via the DOM (`document.createElement` + `setAttribute`)
 * delegates HTML attribute escaping to the browser's serialiser — no manual
 * string-escaping in this module.
 */
import type { CreateFlow201Step } from "@zitadel/api/generated/model";

import { consentChoiceAttributes } from "./consent-choices.js";
import type { Locale } from "./locales/en.js";

export const MANDATORY_GATES_MARKER = "ZL_MANDATORY_GATES";

/** Every atom tag that participates as a named form field. */
const FIELD_ATOM_TAGS = "zl-field, zl-select, zl-checkbox";

export const mandatoryGatesMarkerComment = `<!--${MANDATORY_GATES_MARKER}-->`;

export function patchMandatoryGates(html: string, step: CreateFlow201Step, locale: Locale): string {
  const template = document.createElement("template");
  template.innerHTML = html;
  const fragment = template.content;

  const consent = missingConsent(fragment, step);
  const firstButton = fragment.querySelector("zl-button");
  if (consent && firstButton?.parentNode) {
    firstButton.parentNode.insertBefore(consent, firstButton);
  }

  const additions = collectMissingAtoms(fragment, step, locale);
  // A template with no button gets the summary ahead of the button built
  // for it below.
  if (consent && !consent.parentNode) {
    additions.unshift(consent);
  }
  const marker = findMarkerComment(fragment);

  if (marker?.parentNode) {
    for (const node of additions) {
      marker.parentNode.insertBefore(node, marker);
    }
    marker.remove();
  } else {
    for (const node of additions) {
      fragment.appendChild(node);
    }
  }

  fillConsent(fragment, step, locale);

  return template.innerHTML;
}

function collectMissingAtoms(
  fragment: DocumentFragment,
  step: CreateFlow201Step,
  locale: Locale,
): Element[] {
  const additions: Element[] = [];

  if (step.fields) {
    for (const field of step.fields) {
      if (!field.required) continue;
      if (hasFieldFor(fragment, field.name)) continue;
      additions.push(
        buildField(field.name, field.text_key, field.type, locale, field.required, field.read_only),
      );
    }
  }

  if (step.actions && !hasPrimaryButton(fragment)) {
    const primary = step.actions.find((action) => action.primary);
    if (primary) {
      additions.push(buildSubmit(primary.name, primary.text_key, locale));
    }
  }

  return additions;
}

/**
 * An empty summary for the consent step, when the step has one to show and
 * the template rendered none. {@link fillConsent} says what it shows.
 */
function missingConsent(fragment: DocumentFragment, step: CreateFlow201Step): Element | null {
  if (!step.consent || fragment.querySelector("zl-consent")) return null;
  const el = document.createElement("zl-consent");
  el.setAttribute("data-testid", "zitadel-consent");
  return el;
}

/**
 * Gives every `<zl-consent>` who asks, where the answer goes and the step's
 * scopes as its choices, overriding what the template rendered: they are the
 * server's, so a template can place and word the summary but not change what
 * it says or offers. A template that left a row out, or forgot `| json`,
 * would otherwise ask a visitor to allow a client they are not shown. Words
 * the template left out come from the locale.
 */
function fillConsent(fragment: DocumentFragment, step: CreateFlow201Step, locale: Locale): void {
  const consent = step.consent;
  if (!consent) return;
  const { client, resource, scopes } = consent;
  const { name, choices, ...choiceWords } = consentChoiceAttributes(scopes, locale);
  const facts: Record<string, string | undefined> = {
    client: client.name,
    "document-host": client.document_host,
    "redirect-host": client.redirect_host,
    resource,
    name,
    choices,
  };
  const words: Record<string, string> = {
    ...choiceWords,
    "client-label": lookup(locale, "consent.client"),
    "document-label": lookup(locale, "consent.document"),
    "redirect-label": lookup(locale, "consent.redirect"),
    "resource-label": lookup(locale, "consent.resource"),
    "scopes-label": lookup(locale, "consent.scopes"),
    "no-scopes-label": lookup(locale, "consent.no_scopes"),
  };
  // Whether the visitor is warned is the step's to say; how is the template's.
  if (client.loopback) words["loopback-warning"] = lookup(locale, "consent.loopback_warning");
  for (const el of fragment.querySelectorAll("zl-consent")) {
    for (const [attribute, value] of Object.entries(facts)) {
      if (value) el.setAttribute(attribute, value);
      else el.removeAttribute(attribute);
    }
    if (!client.loopback) el.removeAttribute("loopback-warning");
    for (const [attribute, value] of Object.entries(words)) {
      if (!el.getAttribute(attribute)?.trim()) el.setAttribute(attribute, value);
    }
  }
}

function hasPrimaryButton(fragment: DocumentFragment): boolean {
  // CSS attribute selectors with quotes are fine for static values like
  // "primary"; no escaping risk here.
  return Boolean(fragment.querySelector('zl-button[hierarchy="primary"]'));
}

function hasFieldFor(fragment: DocumentFragment, name: string): boolean {
  // A field renders as one of several form-participating atoms depending on
  // its type: <zl-field> (text/email/password), <zl-select> (enum), or
  // <zl-checkbox> (boolean). Match on the shared `name` attribute across all
  // of them — checking only <zl-field> made required <zl-select>/<zl-checkbox>
  // fields look "missing", so the safety net appended a duplicate generic text
  // field at the bottom of the form.
  //
  // We avoid a CSS attribute selector for `name` so we don't have to worry
  // about escaping arbitrary characters in it (it comes from the step JSON);
  // walking the small set of field-atom nodes is fine.
  for (const field of fragment.querySelectorAll(FIELD_ATOM_TAGS)) {
    if (field.getAttribute("name") === name) return true;
  }
  return false;
}

function findMarkerComment(fragment: DocumentFragment): Comment | null {
  const walker = (fragment.ownerDocument ?? document).createTreeWalker(
    fragment,
    NodeFilter.SHOW_COMMENT,
  );
  let node: Node | null = walker.nextNode();
  while (node) {
    if (node.nodeValue?.trim() === MANDATORY_GATES_MARKER) {
      return node as Comment;
    }
    node = walker.nextNode();
  }
  return null;
}

function buildField(
  name: string,
  textKey: string | undefined,
  type: string,
  locale: Locale,
  required: boolean,
  readOnly: boolean | undefined,
): Element {
  const el = document.createElement("zl-field");
  el.setAttribute("name", name);
  el.setAttribute("label", lookup(locale, textKey ?? name));
  el.setAttribute("type", type);
  if (required) {
    el.setAttribute("required", "");
  }
  if (readOnly) {
    el.setAttribute("readonly", "");
  }
  return el;
}

function buildSubmit(name: string, textKey: string | undefined, locale: Locale): Element {
  const el = document.createElement("zl-button");
  el.setAttribute("hierarchy", "primary");
  el.setAttribute("size", "medium");
  el.setAttribute("type", "submit");
  el.setAttribute("block", "");
  el.setAttribute("action", name);
  el.setAttribute("label", lookup(locale, textKey ?? "submit.continue"));
  return el;
}

function lookup(locale: Locale, key: string): string {
  return locale[key] ?? key;
}
