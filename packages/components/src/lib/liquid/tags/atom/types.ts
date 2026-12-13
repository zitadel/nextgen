/**
 * An attribute's value: `null`, `undefined` or `false` leaves the attribute off, `true` writes the
 * bare attribute (like `required`), and a string (even `""`) writes the attribute with that value.
 */
export type AtomValue = string | boolean | null | undefined;

export type AtomAttributes = Record<string, AtomValue>;

/**
 * What a binder returns: the attributes, and optional markup for the element's slots. The binder
 * escapes everything it puts in `children`.
 */
export type AtomBinding = {
  attributes: AtomAttributes;
  children?: string;
};

/** What a binder can read besides its source. */
export type AtomScope = {
  /** Runs a filter of the engine, like `{{ value | name: args }}`. */
  filter: (name: string, ...args: unknown[]) => unknown;
  /** Reads a variable of the template, like `{{ name }}`. */
  variable: (name: string) => unknown;
};

/** Turns the value after `from:` into attributes. */
type AtomBinder<Scope extends AtomScope = AtomScope> = (
  source: unknown,
  scope: Scope,
) => AtomBinding;

/** An element the tag can draw. */
export type AtomDefinition<Scope extends AtomScope = AtomScope> = {
  tag: string;
  /** The attributes the element accepts. Others are dropped unless `allowAttribute` accepts them. */
  attrs: readonly string[];
  /** Without a binder, the keys of `from:` are copied. See the README. */
  bind?: AtomBinder<Scope>;
};

export type AtomTagOptions<Scope extends AtomScope = AtomScope> = {
  atoms: readonly AtomDefinition<Scope>[];
  /** How a template writes the tag. Defaults to `"atom"`. */
  name?: string;
  /** Adds what the host's binders need to the base scope. */
  scope?: (base: AtomScope) => Scope;
  /** Allows attributes outside `attrs`. Defaults to `data-*`, `aria-*`, `class`, `slot`. */
  allowAttribute?: (name: string) => boolean;
  /** Called when a template names an element that is not registered. */
  onUnknownAtom?: (tag: string) => void;
  /** Called when a template writes an attribute the element does not accept. */
  onDroppedAttribute?: (tag: string, name: string) => void;
};
