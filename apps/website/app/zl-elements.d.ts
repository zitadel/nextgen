// JSX for the atoms of @zitadel/components that the showcase's login
// previews render (showcase/login-preview.tsx). The package types its
// orchestrators for React (`@zitadel/components/jsx`), not its atoms; the
// property types come from the atoms' classes, so a property the package
// renames fails the typecheck here.
import type { ZlButton, ZlCard, ZlField, ZlSsoProviders } from "@zitadel/components/atoms";
import type { Attributes, HTMLAttributes } from "react";

// `Attributes` lets a list of atoms carry its keys.
type Atom<Properties> = Attributes & HTMLAttributes<HTMLElement> & Partial<Properties>;

declare module "react" {
  namespace JSX {
    interface IntrinsicElements {
      "zl-card": Atom<Pick<ZlCard, "compact">>;
      "zl-field": Atom<
        Pick<ZlField, "label" | "type" | "placeholder" | "autocomplete" | "required">
      > & { "data-marked"?: boolean };
      "zl-button": Atom<Pick<ZlButton, "hierarchy" | "size" | "type" | "label" | "block">>;
      // `label-format` is the attribute of `labelFormat`, which React sets as
      // an attribute: the property has another name.
      "zl-sso-providers": Atom<Pick<ZlSsoProviders, "providers" | "disabled">> & {
        "label-format"?: string;
        "data-marked"?: boolean;
      };
    }
  }
}
