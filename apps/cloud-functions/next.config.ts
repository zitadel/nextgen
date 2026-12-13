import { fileURLToPath } from "node:url";

import type { NextConfig } from "next";
import { withWorkflow } from "workflow/next";

// The hosted cloud's functions (root ADR 084): route handlers only, under
// /cloud/, which repo-root vercel.json routes to this service. withWorkflow
// compiles the "use workflow" and "use step" functions in src/workflows.
const config: NextConfig = {
  reactStrictMode: true,
  // Keeps `next dev` from writing Next's agent rules into AGENTS.md when an
  // AI coding agent runs it (apps/AGENTS.md).
  agentRules: false,
  // A self-contained server for a container (the AWS test environment,
  // apps/cloud/next.Dockerfile); Vercel builds without it.
  ...(process.env.NEXT_OUTPUT === "standalone"
    ? {
        output: "standalone",
        outputFileTracingRoot: fileURLToPath(new URL("../..", import.meta.url)),
      }
    : {}),
};

export default withWorkflow(config);
