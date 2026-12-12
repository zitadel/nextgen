# Validator

**Status:** Part shipped, part design; each section says which. **Parent:** [`README.md`](README.md). **Scope:** Structural checks only (required atoms present, `{% mandatory_gates %}`). Security (XSS, CSP, filters, DOMPurify) is [`../flowengine/template-security.md`](../flowengine/template-security.md).

## What ships

- **Authoring validator** (`validateLoginTemplate` in `@zitadel/config/template`), run by `zitadel plan` / `apply`. It checks four things: the template is within the size cap, contains none of the banned patterns, carries a `{% mandatory_gates %}` tag, and parses as LiquidJS. It does not look at steps, fields, or atoms.
- **Server gate**, on publish. It mirrors the size cap and the banned patterns only; it cannot parse the LiquidJS dialect.
- **Runtime safety net** in the component, described below.
- **Atom data**, one entry per shipped atom, generated from the atom classes and their templates into `packages/config/src/generated/atoms.ts` (`ATOMS`). The sanitiser, the part forwarding and the `{% atom %}` validator read it. The structural checks below do not read it yet.

The component runs no template validator. It parses and renders the template, and a template that throws renders the bundled default instead.

## Structural validity (design)

A template is structurally valid if, for every reachable step, required fields and gates have matching `<zl-*>` tags. The design is a static pass before render, with `{% mandatory_gates %}` patching gaps at runtime. Only the runtime half exists.

```mermaid
flowchart TB
    T[Template string]
    T --> SEC["Security (XSS, CSP, filters)"]
    T --> STR["Structural (fields, gates, atoms)"]
    SEC --> OK[Allowed to run]
    STR --> OK
```

## Relationship to the security validator

| Concern | Validator | Source | Runs when |
|---|---|---|---|
| XSS, auto-escape, banned filters (`raw`), CSP enforcement, DOMPurify sanitisation | **Security** | [`../flowengine/template-security.md`](../flowengine/template-security.md) | Server-side on save. Non-negotiable. |
| `{% mandatory_gates %}` emitted, template parses | **Authoring** (shipped) | `@zitadel/config/template` | `zitadel plan` / `apply`. |
| Required fields/gates present, one primary action, no unknown atoms | **Structural** (design) | Atom data + flow definition | Not built. |

Authoritative XSS/CSP rules live in `template-security.md`. This file is capability coverage only.

## Atom data

Every `<zl-*>` atom's public surface is generated, not written by hand. `pnpm cem` in `packages/components` reads each atom class and the `part` and `<slot>` names its templates write, and writes `ATOMS` to `packages/config/src/generated/atoms.ts`. For each atom it holds the attributes the class takes, its parts, its slots and its `zl-*` events. Two entries, with the longer lists shortened:

```ts
"zl-field": {
  attributes: ["name", "label", "type", "value", "autocomplete", "required", "invalid", "error"],
  parts: ["root", "label", "input", "help", "error"],
  slots: ["prefix", "suffix", "help"],
  events: ["zl-input", "zl-submit"],
},
"zl-button": {
  attributes: ["hierarchy", "size", "type", "action", "loading", "disabled", "block", "label"],
  parts: ["root", "spinner"],
  slots: ["", "leading", "trailing"],
  events: ["zl-submit"],
},
```

The data is the single source of truth for parts, slots and attributes. It has no step binding (`consumes`) or gate (`satisfies_gate`) field: nothing read them.

## Static validation (design)

Given a flow definition (from the flow engine) and a template:

1. Walk the Liquid AST, noting every `<zl-*>` tag with its bound `name=` or `action=` attribute and the surrounding control flow (`{% if step.name == "password" %}` scopes the element to one branch).
2. For each step the flow can emit, project the template to the elements reachable in that branch.
3. Against the projected set, assert:
   - Every required entry in `fields` has exactly one matching field atom (`<zl-field>`, `<zl-select>` or `<zl-checkbox>`) of that `name`.
   - Every required entry in `gates` has exactly one matching `satisfies_gate` consumer.
   - Exactly one primary `<zl-button>` is reachable.
   - Every secondary entry in `actions` has at most one matching affordance.
   - A trailing `{% mandatory_gates %}` tag is present.
   - No `<zl-*>` tags are unknown to `ATOMS`.

Output is structured: `{ step_name, missing[], unknown[], duplicated[] }`. An editor would surface these inline, and `zitadel plan` / `apply` before upload.

## Runtime safety net

Shipped (`packages/components/src/orchestrator/mandatory-gates.ts`). `{% mandatory_gates %}` is a Liquid tag the built-in templates place at the end of their body. After the template finishes rendering, the component inspects the produced DOM and appends:

- Any required `fields[*]` with no `<zl-field>`, `<zl-select>` or `<zl-checkbox>` of that name.
- The step's primary action as a `<zl-button>`, if no primary button was rendered.

It does not append gate consumers.

On the `consent` step (`step.consent`) it also puts back the summary of what is asked, `<zl-consent>`, when the template rendered none. That one goes before the template's first `<zl-button>` and not at the marker, which the built-in templates place after the actions: nobody is asked to allow a client they are not shown.

Appended nodes use token defaults only.

## What the validator does not check

- **Security.** Handled in [`../flowengine/template-security.md`](../flowengine/template-security.md), not duplicated here.
- Visual layout. A template may render every required element and still be ugly; that's a design concern, not a validation one.
- Performance. Expensive Liquid loops are flagged but not rejected.
- String correctness. String resources are a separate concern (open in [`README.md`](README.md)).
- Accessibility. Part names give us a hook for an accessibility linter (separate concern, deferred).

## Frontend trigger points

Open for the structural pass. Candidates:

- Editor-time only (designer sees squiggles while authoring).
- `zitadel plan` / `apply` refuses to upload an invalid template, beside the authoring checks it already runs.
- Both.

No template validator runs in the component at paint time; it checks the branding object's URLs and `layout` only. See [`schema.md`](schema.md) § Where each check runs.

## See also

- [`templates.md`](templates.md)
- [`../flowengine/flow-engine-nodes.md`](../flowengine/flow-engine-nodes.md)
- [`../flowengine/template-security.md`](../flowengine/template-security.md)
