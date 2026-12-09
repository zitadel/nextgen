import { createFileRoute } from "@tanstack/react-router";

import { api } from "@/api/zitadel";
import { consoleSessionProject } from "@/auth/session";
import { Card } from "@/components/ui/card";
import { CopyButton } from "@/components/ui/copy-button";

/**
 * Home: where sign-in lands. Zitadel is run by an agent over MCP, so this
 * page says where the MCP endpoint is and lists the person's projects; it
 * changes nothing itself.
 */
export const Route = createFileRoute("/_authed/")({
  staticData: { view: "none" },
  loader: async () => {
    const page = await api.listMyProjects({
      exclude_platform: true,
      limit: 50,
      ...consoleSessionProject(),
    });
    return { projects: page.projects ?? [] };
  },
  component: HomeScreen,
});

/** The MCP endpoint of the server that serves this page. */
function mcpEndpoint(): string {
  return `${window.location.origin}/api/v1/mcp`;
}

function HomeScreen() {
  const { projects } = Route.useLoaderData();
  const endpoint = mcpEndpoint();
  const claudeCode = `claude mcp add --transport http zitadel ${endpoint}`;

  return (
    <>
      <section className="flex flex-col gap-2">
        <h1 className="font-serif text-2xl text-foreground">Run Zitadel from your agent</h1>
        <p className="text-muted-foreground text-sm">
          Projects, sign-in, users and events are managed through the Zitadel MCP server. Connect
          your agent, sign in as yourself when it asks, and tell it what you need, such as
          &ldquo;add sign-up and sign-in to my Next.js app&rdquo;.
        </p>
      </section>

      <Card className="flex flex-col gap-3 p-5">
        <h2 className="font-medium text-foreground text-sm">MCP endpoint</h2>
        <div className="flex items-center gap-2">
          <code className="flex-1 truncate rounded bg-muted px-2 py-1 text-sm">{endpoint}</code>
          <CopyButton value={endpoint} label="Copy the MCP endpoint" />
        </div>
        <h2 className="font-medium text-foreground text-sm">Claude Code</h2>
        <div className="flex items-center gap-2">
          <code className="flex-1 truncate rounded bg-muted px-2 py-1 text-sm">{claudeCode}</code>
          <CopyButton value={claudeCode} label="Copy the command" />
        </div>
        <p className="text-muted-foreground text-xs">
          Any client that speaks MCP over HTTP connects the same way. It signs you in here and asks
          you to allow what it may do; you can disconnect it under Account.
        </p>
      </Card>

      <section className="flex flex-col gap-3">
        <h2 className="font-medium text-foreground text-sm">Your projects</h2>
        {projects.length === 0 ? (
          <p className="text-muted-foreground text-sm">
            None yet. Ask your agent to create one for your app.
          </p>
        ) : (
          <ul className="flex flex-col divide-y rounded-md border">
            {projects.map((project) => (
              <li
                key={project.id}
                className="flex items-center justify-between gap-4 px-4 py-3 text-sm"
              >
                <span className="text-foreground">{project.name}</span>
                <code className="text-muted-foreground text-xs">{project.id}</code>
              </li>
            ))}
          </ul>
        )}
      </section>
    </>
  );
}
