/**
 * Whose teams a team command acts on: a project's (`zitadel team member add`),
 * or the platform's (`zitadel platform team member add`). The commands are the
 * same; only their name, and where they connect, differ.
 */
export type TeamFamily = "team" | "platform team";
