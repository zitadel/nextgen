import type { CheckGroup, CheckResult, CheckReport } from "./checks";

const HEADINGS: Record<CheckGroup, string> = {
  apply: "Apply",
  new: "New people",
  existing: "People who signed up before the change",
  profiles: "Returning users, by what they hold",
  security: "Security floor",
  removed: "What the change takes away",
  declared: "Promised in checks.json, and --accept",
  revert: "After a revert (the baseline applied again)",
};

const VERDICTS: Record<CheckReport["verdict"], string> = {
  passed: "✓ Passed",
  failed: "✗ Failed",
  unverified: "? Not verified",
};

/** The report as a person reads it in a terminal or a pull request comment. */
export function formatReport(report: CheckReport): string {
  const { counts } = report;
  const parts = [
    `${counts.passed} passed`,
    counts.failed > 0 ? `${counts.failed} failed` : "",
    counts.unverified > 0 ? `${counts.unverified} not verified` : "",
    counts.accepted > 0 ? `${counts.accepted} accepted on purpose` : "",
  ].filter(Boolean);
  const lines = [
    `${VERDICTS[report.verdict]}: ${report.results.length} checks, ${parts.join(
      ", ",
    )} (${(report.durationMs / 1000).toFixed(1)} s)`,
  ];
  if (report.login === "app" && report.results.some(({ group }) => group !== "apply")) {
    lines.push("  Walked the app's own pages in a browser.");
  }
  if (report.login === "calls" && report.results.some(({ group }) => group !== "apply")) {
    lines.push(
      "  Walked the sign-in calls. What an app's own pages make of them is not part of it.",
    );
  }
  if (report.verdict === "unverified") {
    lines.push("  Nothing failed, and not everything could be checked, so this is not a pass.");
  }
  for (const group of Object.keys(HEADINGS) as CheckGroup[]) {
    const results = report.results.filter((result) => result.group === group);
    if (results.length === 0) {
      continue;
    }
    lines.push("", HEADINGS[group]);
    for (const result of results) {
      lines.push(`  ${mark(result)} ${result.title}  [${result.id}]`);
      if (result.trail.length > 0) {
        lines.push(`      ${result.trail.join(" · ")}`);
      }
      if (result.status === "failed" || result.status === "unverified") {
        lines.push(
          `      → ${result.status === "unverified" ? "not verified: " : ""}${
            result.explanation ?? result.reason ?? "no reason given"
          }`,
        );
        if (result.suggestedFix) {
          lines.push(`      suggested fix: ${result.suggestedFix}`);
        }
        if (result.group !== "apply" && !result.id.startsWith("accept:")) {
          lines.push(
            `      ${
              result.status === "unverified" ? "to go ahead without it" : "if the change means this"
            }: --accept ${result.id}`,
          );
        }
      } else {
        for (const note of result.notes) {
          lines.push(`      ${note}`);
        }
      }
      for (const warning of result.warnings) {
        lines.push(`      ! ${warning}`);
      }
    }
  }
  return lines.join("\n");
}

/** `✓` passed, `!` passed with a warning, `✗` failed, `?` not verified, `~` accepted. */
function mark(result: CheckResult): string {
  switch (result.status) {
    case "failed":
      return "✗";
    case "unverified":
      return "?";
    case "accepted":
      return "~";
    default:
      return result.warnings.length > 0 ? "!" : "✓";
  }
}
