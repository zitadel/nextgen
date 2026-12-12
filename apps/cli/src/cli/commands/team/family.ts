/**
 * Whose teams a team command acts on: a project's (`zitadel team role set`),
 * or the platform's (`zitadel platform team role set`). The commands are the
 * same; only their name, and where they connect, differ.
 */
export type TeamFamily = "team" | "platform team";
