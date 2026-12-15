import type { Advice } from "./wording";

/**
 * What the CLI says of a failed file operation, by the errno the system, or
 * the folder the CLI reads and writes through, gave it. A code with no entry
 * is reported as it states itself.
 */
export const ERRNO_WORDINGS: Readonly<Record<string, Advice>> = {
  EACCES: { hint: "Check file permissions or run with the right user." },
  EPERM: { hint: "Check file permissions or run with the right user." },
  EEXIST: { hint: "A file already exists. Use --force to overwrite or remove it first." },
  ENOENT: { hint: "A required file or directory is missing." },
  ELINK: {
    hint: "Replace the link the message names with a real file or folder inside the project, then run the command again.",
  },
  ELOOP: {
    hint: "Replace one of the links the message names with a real file or folder, then run the command again.",
  },
  EALIAS: {
    hint: "Use the file's full name, with no trailing dot or space, no `:` and no short form such as `ZITADE~1`.",
  },
  EOUTSIDE: {
    hint: "Name a path inside the project; the CLI does not read or write outside it.",
  },
};
