import { conformanceSuite } from "@zitadel/conformance";

// app/router.ts guards /profile.
conformanceSuite({ protectedRoute: "/profile" });
