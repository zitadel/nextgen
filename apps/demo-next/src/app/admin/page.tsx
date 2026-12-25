import { getAuth, getMe } from "@zitadel/sdk-next/server";
import { redirect } from "next/navigation";
import { DEMO_PROJECT_ID } from "@/project";
import { LogoutWidget } from "./widget";

export default async function AdminPage() {
  const auth = await getAuth({ projectId: DEMO_PROJECT_ID });
  const me = await getMe({ projectId: DEMO_PROJECT_ID });
  if (!auth.isAuthenticated || me === null) {
    return (
      <main style={{ padding: "48px", maxWidth: "600px", margin: "0 auto" }}>
        <p>Not signed in</p>
      </main>
    );
  }

  const { identity_links: links } = await me.identityLinks();
  const { teams } = await me.teams();
  // Stands in for #3416: the server does not yet add a person who signs in
  // through a Team's connection to that Team, so the demo app does it here.
  const acmeConnectionId = process.env.DEMO_ACME_CONNECTION_ID;
  if (teams.length === 0 && links.some((link) => link.connection_id === acmeConnectionId)) {
    await addToAcmeTeam(auth.session.userId);
    // A second read in this render returns the first one's cached answer.
    redirect("/admin");
  }

  return (
    <main style={{ padding: "48px", maxWidth: "600px", margin: "0 auto" }}>
      <h1 style={{ fontSize: "24px", fontWeight: 700 }}>Signed in</h1>
      <p>
        Signed in as <strong>{auth.session.identifier ?? auth.session.userId}</strong>
      </p>
      <h2 style={{ fontSize: "16px", fontWeight: 600 }}>Teams</h2>
      {teams.length === 0 ? (
        <p>No Teams</p>
      ) : (
        <ul>
          {teams.map((team) => (
            <li key={team.id}>{team.name}</li>
          ))}
        </ul>
      )}
      <LogoutWidget />
    </main>
  );
}

// Runs on the server only: the project secret never reaches the browser.
async function addToAcmeTeam(userId: string) {
  const url = process.env.ZITADEL_URL ?? "http://localhost:8080";
  const response = await fetch(
    `${url}/api/v1/projects/${DEMO_PROJECT_ID}/teams/${process.env.DEMO_ACME_TEAM_ID}/memberships`,
    {
      method: "POST",
      headers: {
        authorization: `Bearer ${process.env.ZITADEL_PROJECT_SECRET}`,
        "content-type": "application/json",
      },
      body: JSON.stringify({ user_id: userId }),
    },
  );
  if (!response.ok) {
    throw new Error(`Adding the user to the Acme Team failed with HTTP ${response.status}`);
  }
}
