import type {
  JsonObject,
  SchemaEdit,
  ToggleableMethod,
  UserSchema,
  ZitadelConfig,
} from "@/lib/zitadel";
import { aUserSchema } from "@tests/helpers/config";

/**
 * The user schema {@link aUserSchema} builds, without one of its keys.
 *
 * @param key - The key to leave out, such as `x-identifier`.
 * @param overrides - Top-level keys to set in place of the defaults.
 * @returns The schema document.
 */
export function aUserSchemaWithout(key: string, overrides: JsonObject = {}): JsonObject {
  return Object.fromEntries(
    Object.entries(aUserSchema(overrides)).filter(([name]) => {
      return name !== key;
    }),
  );
}

/**
 * A user schema whose only sign-in method is SSO through `providers`.
 *
 * @param providers - What `x-auth-methods.sso.providers` lists.
 * @param overrides - Top-level keys to set in place of the defaults.
 * @returns The schema document.
 */
export function aSchemaListing(
  providers: readonly string[],
  overrides: JsonObject = {},
): JsonObject {
  return aUserSchema({
    "x-auth-methods": { sso: { enabled: true, providers: [...providers] } },
    ...overrides,
  });
}

/**
 * The edit that replaces a configuration's only schema with what `change`
 * makes of it.
 *
 * @param config - The configuration, holding one schema.
 * @param change - What to make of the schema.
 * @returns The edit.
 */
export function aSchemaEdit(
  config: ZitadelConfig,
  change: (schema: UserSchema) => UserSchema,
): SchemaEdit {
  const original = config.schemas.resolve();
  const edited = change(original);
  return { original, edited };
}

/**
 * The edit that switches a method of a configuration's only schema on or off.
 *
 * @param config - The configuration, holding one schema.
 * @param method - The method.
 * @param enabled - Whether the edit switches it on.
 * @returns The edit.
 */
export function aMethodEdit(
  config: ZitadelConfig,
  method: ToggleableMethod,
  enabled: boolean,
): SchemaEdit {
  return aSchemaEdit(config, (schema) => {
    if (enabled) {
      return schema.withMethod(method).document;
    }
    return schema.withoutMethod(method).document;
  });
}
