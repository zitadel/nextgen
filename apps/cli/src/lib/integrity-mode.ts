/**
 * How a project keeps its sign-in configuration consistent, as the server
 * reports it on the project. In a mode other than `off` the project has
 * nothing to release or deploy, so the commands that do are replaced.
 */
type IntegrityMode = "off" | "validate_on_save" | "pinned_logins";

/** The command ids a mode other than `off` replaces, plural aliases included. */
const REPLACED = /^(deploy|releases?|deployments?)(:|$)/;

/** The command each mode runs instead of a replaced one, as the words after the program's name. */
const INSTEAD: Readonly<Record<Exclude<IntegrityMode, "off">, string>> = {
  validate_on_save: "apply",
  pinned_logins: "logins update",
};

/**
 * Whether a project in `mode` replaces the command `id`.
 *
 * @param mode - The project's mode, undefined when the server reports none.
 * @param id - The command's id, as oclif knows it.
 * @returns Whether the command is replaced.
 */
export function replacedIn(mode: string | undefined, id: string): mode is keyof typeof INSTEAD {
  return mode !== undefined && mode in INSTEAD && REPLACED.test(id);
}

/**
 * The command a project in `mode` runs instead of a replaced one.
 *
 * @param mode - The project's mode.
 * @returns The command's words, without the program's name.
 */
export function insteadIn(mode: keyof typeof INSTEAD): string {
  return INSTEAD[mode];
}

/**
 * Whether `id` shows a list of commands, which leaves the replaced ones out.
 *
 * @param id - The command's id, undefined for the root help.
 * @returns Whether it lists commands.
 */
export function listsCommands(id: string | undefined): boolean {
  return id === undefined || id === "help" || id === "commands" || id === "--help" || id === "-h";
}

/** The command ids the pinned_logins mode adds, which are hidden otherwise. */
const ADDED_WITH_LOGINS = /^(apply$|logins:|application:set-login$)/;

/**
 * Whether a project in `mode` adds the command `id`, which is hidden otherwise.
 *
 * @param mode - The project's mode, undefined when the server reports none.
 * @param id - The command's id, as oclif knows it.
 * @returns Whether the command is added.
 */
export function addedIn(mode: string | undefined, id: string): boolean {
  return mode === "pinned_logins" && ADDED_WITH_LOGINS.test(id);
}
