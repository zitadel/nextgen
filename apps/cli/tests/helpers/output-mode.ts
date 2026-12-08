import { beforeAll } from "vitest";

import { Output } from "@/lib/ui/output";

/**
 * Starts every file on a plain, human run, as a fresh module graph would.
 *
 * `Output` keeps the mode a run settled in module state, and the files in the
 * shared graph (`helpers/isolation.ts`) keep their worker's modules: without
 * this, a file that settled `--json` hands it to whichever file runs next.
 * Once per file, before the file's own hooks, so a file that settles a mode
 * for all its tests keeps it.
 */
beforeAll(() => {
  Output.settle({ json: false, color: false });
});
