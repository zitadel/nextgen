import { createFileRoute } from "@tanstack/react-router";
import { getProjectEvent, listChainEvents, listRequestEvents } from "@/features/events/api";
import {
  EventPanel,
  EventPanelMessage,
  EventPanelPending,
} from "@/features/events/components/event-panel";
import { projectScopeDeps, requireProjectScope } from "@/features/projects/project-scope";
import { HttpNotFoundError } from "@zitadel/api/runtime/fetch";
import { describeError } from "@/lib/api-error";

/**
 * One event, in the drawer over Events' list (`EventSheet`, drawn by the list's
 * route): a row opens it, the overview's recent activity links to it, and a
 * link to it opens the list beside it under the filters it carries.
 *
 * Beside the event the drawer lists the events it belongs with, oldest first:
 * - An event of a chain gets the whole chain, one range of the correlation
 *   index: for a sign-in every call of it, its checks, and the session and token
 *   it ended in. Its request's events are among them.
 * - Any other event gets its request's, one range of the request index: what
 *   an API call changed, or which call a change came from.
 *
 * An event is read-only: nothing here edits or removes it.
 */
export const Route = createFileRoute("/_authed/events/$eventId")({
  staticData: { view: "details", scope: "project", resource: "event" },
  loaderDeps: projectScopeDeps,
  loader: async ({ params, deps }) => {
    const projectId = requireProjectScope(deps.project);
    const event = await getProjectEvent(projectId, params.eventId);
    if (event.correlation_id) {
      return { event, chain: await listChainEvents(projectId, event.correlation_id) };
    }
    const request = event.request_id
      ? await listRequestEvents(projectId, event.request_id)
      : undefined;
    return { event, request };
  },
  pendingComponent: EventPanelPending,
  errorComponent: EventError,
  component: EventScreen,
});

function EventScreen() {
  const { event, request, chain } = Route.useLoaderData();
  return <EventPanel event={event} request={request} chain={chain} />;
}

/**
 * The drawer when its event cannot be read: gone (retention deletes events by
 * age, so a kept link can outlive one), never this project's, or the server
 * failed. Its close leads back to the list.
 */
function EventError({ error }: { error: unknown }) {
  if (error instanceof HttpNotFoundError) {
    return (
      <EventPanelMessage title="Event not found">
        This project holds no event with this ID.
      </EventPanelMessage>
    );
  }
  return (
    <EventPanelMessage title="Event">
      {describeError(error, "Could not load this event.")}
    </EventPanelMessage>
  );
}
