// Removes the record of the shared cases that ran, then runs a test command:
// node ../auth-testdata/record.mjs <command> [arguments]
import { spawnSync } from "node:child_process";
import { rmSync } from "node:fs";

const [command, ...args] = process.argv.slice(2);
rmSync("test-output/vectors.txt", { force: true });
process.exit(spawnSync(command, args, { stdio: "inherit" }).status ?? 1);
