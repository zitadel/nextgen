# The `{% atom %}` tag

A LiquidJS tag that draws a custom element from data, so a template does not
copy every attribute by hand. It knows nothing about the app around it. The
host registers the elements it wants drawn.

## Before and after

Without the tag, a template writes each attribute itself:

```liquid
<x-card
  heading="{{ card.heading }}"
  footer-text="{{ card.footer_text }}"
  {% if card.required %}required{% endif %}
></x-card>
```

With the tag, it names the element and where the data is:

```liquid
{% atom tag: "x-card", from: card %}
```

## Overriding an attribute

Anything written after `from:` is an attribute. It wins over what the
element's binder set.

```liquid
{% atom tag: "x-card", from: card, heading: "Hello", footer-text: nil, required: true %}
```

| Written value       | Result                                            |
| ------------------- | ------------------------------------------------- |
| `nil` or `false`    | Attribute left off. Removes one the binder set.   |
| an unset variable   | Ignored. The binder's value stays.                |
| a list or object    | Attribute with that value as JSON.                |
| `true`              | Bare attribute, like `required`.                  |
| `"text"`, `""`      | Attribute with that value. `""` is an empty value. |

Attributes the element does not list in `attrs` are dropped, except `data-*`,
`aria-*`, `class` and `slot` (change this with `allowAttribute`).

## Without a binder

With no `bind`, the tag copies the keys of the `from:` value. A key is copied
when it is in `attrs`, or when `allowAttribute` accepts it, so `data_testid`
becomes `data-testid` and `aria_label` becomes `aria-label`. Two keys are not
attributes:

- `text` becomes the element's inner text, escaped.
- `slot_<name>` becomes a `<span slot="<name>">` child, escaped. Underscores in
  the name become dashes, so `slot_form_help` is `slot="form-help"`. A blank or
  non-string value is skipped.

```liquid
{% atom tag: "x-note", from: note %}
```

With `x-note` registered with `attrs: ["heading"]`, and `note` set to `{ heading: "Hi", data_testid: "card", text: "Body", slot_help: "Need help" }`,
this writes:

```html
<x-note heading="Hi" data-testid="card">Body<span slot="help">Need help</span></x-note>
```

## Registering it

```ts
import { registerAtomTag } from "./lib/liquid/tags/atom";

registerAtomTag(engine, {
  atoms: [
    { tag: "x-card", attrs: ["heading", "footer-text", "required"], bind: bindCard },
    { tag: "x-badge", attrs: ["label"] },
  ],
});
```

`bind` is optional. It reads the `from:` value and returns the attributes:

```ts
function bindCard(source, scope) {
  const card = source as { title: string; footer: string; mandatory: boolean };
  return {
    attributes: {
      heading: card.title,
      "footer-text": card.footer,
      required: card.mandatory,
    },
  };
}
```

Without `bind`, the keys of the `from:` value are copied as described above
(`footer_text` is read as `footer-text`).

A binder can also return `children`, markup placed inside the element. It must
escape what it puts there (`escapeText` and `escapeAttribute` in `markup.ts`).

## What a binder can read

The `scope` argument has two functions:

- `scope.filter("name", ...args)` runs a filter of the engine.
- `scope.variable("name")` reads a variable of the template.

A host that needs more (a dictionary, say) passes `scope: (base) => ({ ...base, locale })`
in the options. Binders then receive the extended scope.

## Options

| Option            | Meaning                                                     |
| ----------------- | ----------------------------------------------------------- |
| `atoms`           | The elements the tag can draw.                              |
| `name`            | How a template writes the tag. Default `atom`.              |
| `scope`           | Adds what the host's binders need to the base scope.        |
| `allowAttribute`  | Allows attributes outside `attrs`.                          |
| `onUnknownAtom`   | Called when a template names an element nobody registered.  |
| `onDroppedAttribute` | Called when a template writes an attribute the element does not accept. |

## Files

- `register.ts` is the tag.
- `markup.ts` escapes text and writes attributes.
- `types.ts` has the types.
- `index.ts` is what the host imports.
