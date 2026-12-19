import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useQuery } from "@connectrpc/connect-query";
import { faListTimeline } from "@fortawesome/sharp-regular-svg-icons/faListTimeline";
import { useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { SecurityEventService } from "~/gen/emailauthn/admin/v1/security_event_service_pb";
import type { User } from "~/gen/emailauthn/v1/user_pb";
import { SecurityEventTable } from "~/security/EventTable";
import { EmptyState, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";

const RECENT = 15;

export function UserEvents({ user }: { user: User }) {
  const { project } = useProject();
  const navigate = useNavigate();
  const events = useQuery(SecurityEventService.method.listSecurityEvents, {
    parent: project.name,
    filter: { endUser: user.name },
    pageSize: RECENT,
  });
  const security = `../security?user=${lastSegment(user.name)}`;

  return (
    <Section
      title="Recent events"
      flush
      actions={
        <wa-button size="s" appearance="outlined" onClick={() => navigate(security)}>
          All events for this user
        </wa-button>
      }
    >
      <QueryView query={events}>
        {(data) =>
          data.events.length === 0 ? (
            <EmptyState icon={faListTimeline} title="No events yet">
              Sign-ins, credential changes, and emails for this user appear here as they happen.
            </EmptyState>
          ) : (
            <SecurityEventTable
              events={data.events}
              label="Recent events for this user"
              onOpen={(event) => navigate(`${security}&event=${lastSegment(event.name)}`)}
            />
          )
        }
      </QueryView>
    </Section>
  );
}
