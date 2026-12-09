import type { Reporter } from "vitest/node";

import { writeReport } from "../../src/report.ts";
import { settings } from "./settings.ts";

/** After an eval run, write out/report.md and out/report.json and print the Markdown. */
export default class StoryReport implements Reporter {
  onTestRunEnd(): void {
    try {
      process.stdout.write(`\n${writeReport(settings.outDir)}\n`);
    } catch (error) {
      process.stderr.write(
        `could not write the report: ${error instanceof Error ? error.message : String(error)}\n`,
      );
    }
  }
}
