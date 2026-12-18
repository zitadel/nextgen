import { getAuth } from "@zitadel/sdk-next/server";
import { redirect } from "next/navigation";
import { DEMO_PROJECT_ID } from "../../project";
import { LoginWidget } from "./widget";

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ purpose?: string | string[] }>;
}) {
  const params = await searchParams;
  const raw = params.purpose;
  const purposeParam = Array.isArray(raw) ? raw[0] : raw;
  // User-activation invite links open `/login?purpose=invite#token=…`.
  // Resolve purpose before the authenticated-session redirect so an invite
  // still mounts when the visitor is already signed in.
  const purpose = purposeParam === "invite" ? "invite" : "login";
  if (purpose !== "invite") {
    const session = await getAuth({ projectId: DEMO_PROJECT_ID });
    if (session.isAuthenticated) {
      redirect("/admin");
    }
  }
  return (
    <main
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "center",
        justifyContent: "center",
        background: "#f3f4f6",
      }}
    >
      <LoginWidget purpose={purpose} />
    </main>
  );
}
