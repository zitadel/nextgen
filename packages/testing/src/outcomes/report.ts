import type { CheckGroup, OutcomeReport } from "./checks";

const HEADINGS: Record<CheckGroup, string> = {
  apply: "Apply",
  new: "New people",
  existing: "People who signed up before the change",
  security: "Security floor",
};

/** The report as a person reads it in a terminal or a pull request comment. */
export function formatReport(report: OutcomeReport): string {
  const failed = report.results.filter((result) => !result.ok).length;
  const unchecked = report.results.filter((result) => result.unchecked).length;
  const lines = [
    `${failed === 0 ? "✓" : "✗"} ${report.results.length} login outcome checks, ${failed} failed${
      unchecked > 0 ? `, ${unchecked} not checked` : ""
    } (${(report.durationMs / 1000).toFixed(1)} s)`,
  ];
  for (const group of Object.keys(HEADINGS) as CheckGroup[]) {
    const results = report.results.filter((result) => result.group === group);
    if (results.length === 0) {
      continue;
    }
    lines.push("", HEADINGS[group]);
    for (const result of results) {
      const mark = !result.ok ? "✗" : result.warnings.length > 0 ? "!" : "✓";
      lines.push(`  ${mark} ${result.title}`);
      if (result.trail.length > 0) {
        lines.push(`      ${result.trail.join(" · ")}`);
      }
      if (result.failure) {
        lines.push(`      → ${result.failure}`);
      }
      for (const note of result.ok ? result.notes : []) {
        lines.push(`      ${note}`);
      }
      for (const warning of result.warnings) {
        lines.push(`      ! ${warning}`);
      }
    }
  }
  return lines.join("\n");
}
