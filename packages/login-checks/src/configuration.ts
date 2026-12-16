import { readFile } from "node:fs/promises";
import { join } from "node:path";

/**
 * A file of a configuration cannot be read as what it has to be: JSON that
 * does not parse, or a `checks.json` that holds something a promise cannot
 * say.
 *
 * The run throws it before it creates a project or walks anything, since no
 * check means anything about a configuration that cannot be read. Whoever runs
 * the checks tells the developer, who fixes the file.
 */
export class ConfigurationError extends Error {
  /** The file, from the folder that holds `.zitadel/`. */
  readonly file: string;
  /** What is wrong with it. */
  readonly problem: string;
  /**
   * Which configuration the file belongs to: the one being checked, or the
   * one from before the change it is compared with.
   */
  readonly side: "change" | "baseline";

  constructor(file: string, problem: string, side: "change" | "baseline" = "change") {
    super(`${file}: ${problem}`);
    this.name = "ConfigurationError";
    this.file = file;
    this.problem = problem;
    this.side = side;
  }
}

/**
 * Read what the configuration before the change holds, so a file that cannot
 * be read there says which of the two configurations it belongs to.
 */
export async function fromBaseline<T>(reading: Promise<T>): Promise<T> {
  try {
    return await reading;
  } catch (error) {
    if (error instanceof ConfigurationError) {
      throw new ConfigurationError(error.file, error.problem, "baseline");
    }
    throw error;
  }
}

/**
 * A JSON file of a configuration, parsed.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @param file - The file, from that folder.
 */
export async function readJson<T>(configDir: string, file: string): Promise<T> {
  const raw = await readFile(join(configDir, file), "utf8");
  try {
    return JSON.parse(raw) as T;
  } catch (error) {
    throw new ConfigurationError(file, notJson(error));
  }
}

/** What is wrong with text that does not parse as JSON, in the parser's words. */
export function notJson(error: unknown): string {
  return `not valid JSON (${error instanceof Error ? error.message : String(error)})`;
}
