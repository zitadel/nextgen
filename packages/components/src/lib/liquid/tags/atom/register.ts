import type { Liquid } from "liquidjs";

import { forward, literal, writeAttribute } from "./markup.js";
import type {
  AtomAttributes,
  AtomBinding,
  AtomDefinition,
  AtomScope,
  AtomTagOptions,
} from "./types.js";

// The tag's own keys. They are never written as attributes.
const RESERVED_KEYS = ["tag", "from"];

function isGlobalAttribute(name: string): boolean {
  if (name === "class" || name === "slot") {
    return true;
  }
  return name.startsWith("data-") || name.startsWith("aria-");
}

type FilterHandler = (this: unknown, ...args: unknown[]) => unknown;

// LiquidJS keeps a filter either as a function or as { handler }.
function filterHandler(engine: Liquid, name: string): FilterHandler | undefined {
  const filter = engine.filters[name];
  if (typeof filter === "function") {
    return filter as FilterHandler;
  }
  return filter?.handler as FilterHandler | undefined;
}

// A quoted string, or a number, keyword or variable path such as `a.b[0]`.
const VALUE = `(?:"[^"]*"|'[^']*'|[\\w.-]+(?:\\[[^\\]]*\\][\\w.-]*)*)`;
const PAIR = `[\\w-]+\\s*:\\s*${VALUE}`;
const ARGUMENTS = new RegExp(`^\\s*(?:${PAIR}(?:\\s*,\\s*${PAIR})*\\s*,?)?\\s*$`);

// What a binder can read while the tag renders.
function createScope(
  engine: Liquid,
  context: {
    getSync: (path: string[]) => unknown;
  },
): AtomScope {
  return {
    filter(name, ...args) {
      return filterHandler(engine, name)?.call(
        {
          context,
        },
        ...args,
      );
    },
    variable(name) {
      return context.getSync([name]);
    },
  };
}

// Without a binder: the keys of `from:` the element accepts, or that
// allowAttribute accepts, plus the inner text and slots.
function defaultBinding(
  source: unknown,
  accepted: ReadonlySet<string>,
  allowAttribute: (name: string) => boolean,
): AtomBinding {
  const copied = forward(source, (name) => accepted.has(name) || allowAttribute(name));
  if (copied.children === "") {
    return {
      attributes: copied.attributes,
    };
  }
  return {
    attributes: copied.attributes,
    children: copied.children,
  };
}

// The attributes of the binder, then the ones the template wrote over them.
function collectAttributes(
  binding: {
    attributes: AtomAttributes;
  },
  templateKeys: Record<string, unknown>,
): AtomAttributes {
  const attributes = {
    ...binding.attributes,
  };
  for (const [name, value] of Object.entries(templateKeys)) {
    const written = literal(value);
    // An unset variable keeps the prepared value. Only nil and false remove it.
    if (!RESERVED_KEYS.includes(name) && written !== undefined) {
      attributes[name] = written;
    }
  }
  return attributes;
}

export function registerAtomTag<Scope extends AtomScope = AtomScope>(
  engine: Liquid,
  options: AtomTagOptions<Scope>,
): void {
  const allowAttribute = options.allowAttribute ?? isGlobalAttribute;
  const definitions = new Map<string, AtomDefinition<Scope>>();
  for (const atom of options.atoms) {
    definitions.set(atom.tag, atom);
  }

  const name = options.name ?? "atom";

  engine.registerTag(name, {
    // LiquidJS skips what it cannot read here, a filter included, without a word.
    parse(token) {
      if (!ARGUMENTS.test(token.args)) {
        throw new Error(
          `{% ${name} %} takes only "name: value" pairs separated by commas, without filters`,
        );
      }
    },
    render(context, _emitter, templateKeys: Record<string, unknown>) {
      let tag = "";
      if (typeof templateKeys.tag === "string") {
        tag = templateKeys.tag;
      }
      const definition = definitions.get(tag);
      if (definition === undefined) {
        options.onUnknownAtom?.(tag);
        return "";
      }

      const accepted = new Set(definition.attrs);
      const baseScope = createScope(engine, context);
      const scope = options.scope ? options.scope(baseScope) : (baseScope as Scope);

      let binding: AtomBinding;
      if (definition.bind) {
        binding = definition.bind(templateKeys.from, scope);
      } else {
        binding = defaultBinding(templateKeys.from, accepted, allowAttribute);
      }

      for (const key of Object.keys(templateKeys)) {
        if (!RESERVED_KEYS.includes(key) && !accepted.has(key) && !allowAttribute(key)) {
          options.onDroppedAttribute?.(tag, key);
        }
      }

      const written: string[] = [];
      for (const [name, value] of Object.entries(collectAttributes(binding, templateKeys))) {
        if (accepted.has(name) || allowAttribute(name)) {
          written.push(writeAttribute(name, value));
        }
      }

      const attributes = written.filter((attribute) => attribute !== "").join(" ");
      const open = attributes === "" ? tag : `${tag} ${attributes}`;
      return `<${open}>${binding.children ?? ""}</${tag}>`;
    },
  });
}
