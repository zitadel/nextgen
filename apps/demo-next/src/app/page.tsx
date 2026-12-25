// The start page of the Team connections demo (demo/team-connections/README.md).
// The Team id comes from the demo's run script, as a SaaS app would read it
// from its own customer record.
export default function Home() {
  const acmeTeamId = process.env.DEMO_ACME_TEAM_ID;
  return (
    <main style={{ padding: "48px", maxWidth: "600px", margin: "0 auto" }}>
      <h1 style={{ fontSize: "24px", fontWeight: 700 }}>Team connections demo</h1>
      <ul style={{ lineHeight: 2 }}>
        <li>
          {acmeTeamId ? (
            <a href={`/login?team_id=${encodeURIComponent(acmeTeamId)}`}>Acme's link</a>
          ) : (
            <span>Acme's link (DEMO_ACME_TEAM_ID is not set)</span>
          )}
        </li>
        <li>
          <a href="/login">Public sign-in</a>
        </li>
      </ul>
    </main>
  );
}
