import { basename } from "node:path";

import { Change, type Notice } from "@/lib/zitadel/change";
import { PinnedCollection } from "@/lib/zitadel/resources/collection";
import { AmbiguousSchemaError, NoSignInLeftError, SchemaNotFoundError } from "@/lib/zitadel/errors";
import type { UserSchema } from "@/lib/zitadel/resources/schemas/schema";
import {
  type ForceOptions,
  type SchemaEdit,
  TOGGLEABLE_METHODS,
  type ToggleableMethod,
} from "@/lib/zitadel/resources/schemas/types";
import { CONFIG_DIRECTORIES } from "@/lib/zitadel/types";

/**
 * What a name ends with to name a schema by its file alone.
 */
const FILE_SUFFIX = ".json";

/**
 * The user schemas under `.zitadel/schemas/`, turning their own sign-in
 * methods, password and passkey, on and off, and who can still sign in after
 * an edit.
 *
 * @remarks
 * What a schema enables is what people can sign in with: nothing else has to
 * offer it. The sign-in checks are public because every edit to a schema is
 * held to them, including the provider edits the connections make.
 */
export class Schemas extends PinnedCollection<UserSchema> {
  /**
   * The kind of file the collection owns.
   */
  readonly kinds = ["schema"] as const;

  /**
   * Where a document goes when no file holds its handle.
   */
  protected readonly directory = CONFIG_DIRECTORIES.schemas;

  /**
   * Turn a method on for a user schema.
   *
   * @param schema - The schema.
   * @param method - The method.
   * @returns The change.
   * @throws {@link RefusedEditError} When the schema's methods are not the
   *   shape the edit writes, or password is enabled without an identifier.
   */
  enable(schema: UserSchema, method: ToggleableMethod): Change {
    const edited = schema.withMethod(method).document;
    return new Change({ before: this.config, after: this.config.with(edited) });
  }

  /**
   * Turn a method off for a user schema.
   *
   * @param schema - The schema.
   * @param method - The method.
   * @param options - Whether to leave the schema with no way to sign in.
   * @returns The change.
   * @throws {@link RefusedEditError} When the schema's methods are not the
   *   shape the edit writes.
   * @throws {@link NoSignInLeftError} When it is the last way to sign in and
   *   `force` is not set.
   */
  disable(schema: UserSchema, method: ToggleableMethod, options: ForceOptions = {}): Change {
    const edited = schema.withoutMethod(method).document;
    const edit = { original: schema, edited };
    this.assertSignInLeft(edit, method, options.force === true);
    return new Change({
      before: this.config,
      after: this.config.with(edited),
      notices: this.describeSignIn(edit, options.dryRun === true),
    });
  }

  /**
   * List the schemas that list a provider in `sso.providers`.
   *
   * @param slug - The provider, as a file names it.
   * @returns The schemas.
   */
  listOffering(slug: string): readonly UserSchema[] {
    return this.all.filter((schema) => {
      return schema.lists(slug);
    });
  }

  /**
   * Resolve the schema a name picks: its file name or its `objectType`, or the
   * only schema when no name is given.
   *
   * @remarks
   * A name that fits more than one schema is refused rather than guessed, and
   * `<file>.json` names a schema by its file alone, which {@link nameUniquely}
   * gives where the file name alone would not do. A path to the file, such as
   * `.zitadel/schemas/customers.json`, names it by its file name too.
   *
   * @param requested - The name, if any.
   * @returns The schema.
   * @throws {@link SchemaNotFoundError} When there is no schema at all, or
   *   none has the name.
   * @throws {@link AmbiguousSchemaError} When more than one schema fits, or
   *   there are several and no name is given.
   */
  resolve(requested?: string): UserSchema {
    const only = this.all[0];
    if (only === undefined) {
      throw new SchemaNotFoundError(requested, this.all);
    }
    if (requested === undefined) {
      if (this.all.length > 1) {
        throw new AmbiguousSchemaError(undefined, this.all);
      }
      return only;
    }
    const byFile = requested.endsWith(FILE_SUFFIX);
    const wanted = byFile ? basename(requested, FILE_SUFFIX) : requested;
    const matches = this.all.filter((schema) => {
      return schema.name === wanted || (!byFile && schema.objectType === wanted);
    });
    const match = matches[0];
    if (match === undefined) {
      throw new SchemaNotFoundError(wanted, this.all);
    }
    if (matches.length > 1) {
      throw new AmbiguousSchemaError(wanted, matches);
    }
    return match;
  }

  /**
   * Name a schema the way {@link resolve} picks it and no other: its file
   * name, or `<file>.json` when that name is also another schema's
   * `objectType`.
   *
   * @param schema - The schema.
   * @returns The name.
   */
  nameUniquely(schema: UserSchema): string {
    const shadowed = this.all.some((other) => {
      return other.path !== schema.path && other.objectType === schema.name;
    });
    if (shadowed) {
      return `${schema.name}${FILE_SUFFIX}`;
    }
    return schema.name;
  }

  /**
   * Refuse an edit that leaves a schema no way to sign in, unless the caller
   * asked for it with `force`.
   *
   * @remarks
   * The refusal names the methods the schema could take instead: those it
   * did not enable before, which leaves out the one being turned off, and
   * password only where the schema has an identifier to take it.
   *
   * @param edit - The edit.
   * @param disabling - What it turns off: a method, or a provider.
   * @param force - Whether the caller asked for it anyway.
   * @throws {@link NoSignInLeftError} When it leaves no way in and `force` is
   *   not set.
   */
  assertSignInLeft(edit: SchemaEdit, disabling: string, force: boolean): void {
    if (force || !this.removesLastWayIn(edit)) {
      return;
    }
    const schema = edit.original;
    const alternatives = TOGGLEABLE_METHODS.filter((method) => {
      if (schema.usableMethods.includes(method)) {
        return false;
      }
      return method !== "password" || schema.hasIdentifier;
    });
    throw new NoSignInLeftError({
      path: schema.path,
      schema: schema.name,
      disabling,
      usable: schema.usableMethods,
      alternatives,
    });
  }

  /**
   * Describe who can sign in after an edit, for the person who made it.
   *
   * @param edit - The edit.
   * @param dryRun - Whether the edit is only previewed, so what it leaves is
   *   said as what it would leave.
   * @returns A warning when nobody can sign in with the schema any more, or
   *   nothing.
   */
  describeSignIn(edit: SchemaEdit, dryRun: boolean = false): readonly Notice[] {
    if (!this.removesLastWayIn(edit)) {
      return [];
    }
    const left = dryRun ? "would be left" : "is left";
    return [
      {
        severity: "warning",
        message: `${edit.edited.name} ${left} with no way to sign in. Its users can only be managed through the API.`,
      },
    ];
  }

  /**
   * Whether an edit takes a schema from some way to sign in to none.
   *
   * @param edit - The edit.
   * @returns Whether it does.
   */
  removesLastWayIn(edit: SchemaEdit): boolean {
    return edit.original.usableMethods.length > 0 && edit.edited.usableMethods.length === 0;
  }
}
