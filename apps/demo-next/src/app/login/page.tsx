import { getAuth } from "@zitadel/sdk-next/server";
import { redirect } from "next/navigation";
import { DEMO_PROJECT_ID } from "../../project";
import { LoginWidget } from "./widget";

export default async function LoginPage() {
  const session = await getAuth({ projectId: DEMO_PROJECT_ID });
  if (session.isAuthenticated) {
    redirect("/admin");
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
      <LoginWidget />
    </main>
  );
}
