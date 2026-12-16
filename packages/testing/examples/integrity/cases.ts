import type { Demo } from "./demo";

/** The integrity mode the demo project runs in on this branch. */
export const mode: "off" | "validate_on_save" | "pinned_logins" = "off";

/**
 * The cases of this branch. The base branch has no acceptance cases: it
 * releases and deploys the fixture the existing way, which proves the
 * fixture is a valid project.
 */
export async function cases(demo: Demo): Promise<void> {
  demo.step("Fixture: build and deploy with the mode off");
  const release = await demo.call("POST", "/releases/build", {
    bundle: demo.bundle(),
    message: "integrity fixture",
  });
  demo.expect("fixture builds", release.status === 201, String(release.status));
  const deployment = await demo.call("POST", "/deployments", {
    release_id: release.body?.id,
    targets: "primary",
  });
  demo.expect("fixture deploys", deployment.status === 201, String(deployment.status));

  demo.step("CLI: commands are listed and run with the mode off");
  const listed = await demo.cli(["--help"]);
  demo.expect("help lists deploy", /^\s*deploy\b/m.test(listed.output), "see above");

  demo.step("CLI: a project in another mode hides release, deployment and deploy");
  await demo.call("PATCH", "", { integrity_mode: "validate_on_save" });
  const hidden = await demo.cli(["--help"]);
  demo.expect(
    "help leaves them out",
    !/^\s*(deploy|release|deployment)\b/m.test(hidden.output),
    "see above",
  );
  const commands = await demo.cli(["commands"]);
  demo.expect(
    "the command list leaves them out",
    !/^\s*(deploy|release|deployment)\b/m.test(commands.output),
    "see above",
  );
  const refused = await demo.cli(["deploy", "-m", "demo", "--non-interactive"]);
  demo.expect(
    "deploy names the command to use instead",
    refused.exitCode !== 0 && refused.output.includes("apply instead"),
    `exit ${refused.exitCode}`,
  );
  const rolled = await demo.cli(["deployment", "list", "--non-interactive"]);
  demo.expect(
    "deployment list names the command to use instead",
    rolled.exitCode !== 0 && rolled.output.includes("apply instead"),
    `exit ${rolled.exitCode}`,
  );
  await demo.call("PATCH", "", { integrity_mode: "off" });
}
