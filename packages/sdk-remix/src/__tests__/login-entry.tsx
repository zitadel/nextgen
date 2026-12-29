/** @jsxImportSource remix/component */
import { clientEntry, type EntryComponent, type Handle } from "remix/component";

import { ZitadelLogin } from "../components";

/** The props the hydration spec renders the server markup with. */
export type LoginEntryProps = {
  project: { projectId: string; proxyPath: string };
  purpose?: "login" | "register";
  resumeAttemptId?: string;
};

/** The details of the sign-ins the hydrated login completed. */
export const completed: unknown[] = [];

/** The client entry the hydration spec renders on the server and hydrates in the browser. */
export const LoginEntry: EntryComponent<LoginEntryProps> = clientEntry<LoginEntryProps>(
  "/login-entry.js#LoginEntry",
  function LoginEntry(handle: Handle<LoginEntryProps>) {
    return () => (
      <ZitadelLogin
        {...handle.props}
        onLoginComplete={(detail) => {
          completed.push(detail);
        }}
      />
    );
  },
);
