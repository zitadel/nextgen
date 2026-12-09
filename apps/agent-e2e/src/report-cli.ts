import { join } from "node:path";

import { packageRoot } from "./paths.ts";
import { writeReport } from "./report.ts";

process.stdout.write(writeReport(process.env.OUT ?? join(packageRoot, "out")));
