import { HttpResponse } from "msw";

/**
 * The backend's `401` for `GET` / `DELETE /sessions/me` with no live session, with the
 * envelope the Go server sends (`internal/api/session.go`, the openapi's `auth-unauthorized`).
 */
export const unauthorized = (): Response =>
  HttpResponse.json(
    { code: "auth.unauthorized", message: "Missing or invalid session token." },
    { status: 401 },
  );
