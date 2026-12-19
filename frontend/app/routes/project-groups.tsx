import { PAGE_DOCS } from "~/site";
import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useInfiniteQuery } from "@connectrpc/connect-query";
import { faPeopleGroup } from "@fortawesome/sharp-regular-svg-icons/faPeopleGroup";
import { faPlus } from "@fortawesome/sharp-regular-svg-icons/faPlus";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { Link, useNavigate } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { formatCount } from "~/data/format";
import { autoJoinText, GROUP_PAGE_SIZE } from "~/data/groups";
import { LoadMore, byPageToken } from "~/data/paging";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import { GroupDialog } from "~/ui/GroupDialog";
import { EmptyState, PageHeader, Section } from "~/ui/Page";
import { QueryView } from "~/ui/Query";
import { Row, Table, Td, Th } from "~/ui/Table";
import { Time } from "~/ui/Time";
import { toast } from "~/ui/toast";

export default function ProjectGroups() {
  const { project, canDevelop } = useProject();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
  const groups = useInfiniteQuery(
    ProjectGroupService.method.listProjectGroups,
    { parent: project.name, pageSize: GROUP_PAGE_SIZE, pageToken: "" },
    byPageToken,
  );
  const newButton = canDevelop && (
    <wa-button variant="brand" onClick={() => setCreating(true)}>
      <FontAwesomeIcon slot="start" icon={faPlus} />
      New group
    </wa-button>
  );

  return (
    <>
      <PageHeader
        docs={PAGE_DOCS.groups}
        title="Groups"
        description="Named sets of users. A user's groups ride in every access token as the groups claim, by ID, and an OpenID Connect client can admit only certain groups."
        actions={newButton}
      />

      <Section flush>
        <QueryView query={groups}>
          {(data) => {
            const rows = data.pages.flatMap((page) => page.groups);
            if (rows.length === 0) {
              return (
                <EmptyState icon={faPeopleGroup} title="No groups yet" action={newButton}>
                  Create a group such as “Staff” or “Beta testers”, add users to it, and read the
                  groups claim in your backend to decide what each user may do.
                </EmptyState>
              );
            }
            return (
              <>
                <Table label="Groups">
                  <thead>
                    <tr>
                      <Th>Name</Th>
                      <Th className="text-right">Group members</Th>
                      <Th>Automatic membership</Th>
                      <Th>Created</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((group) => (
                      <Row key={group.name} onClick={() => navigate(lastSegment(group.name))}>
                        <Td>
                          <Link
                            to={lastSegment(group.name)}
                            className="block max-w-96 font-medium wrap-break-word hover:underline"
                            onClick={(click) => click.stopPropagation()}
                          >
                            {group.displayName}
                          </Link>
                          {group.description && (
                            <div className="max-w-96 truncate text-xs text-quiet">
                              {group.description}
                            </div>
                          )}
                        </Td>
                        <Td className="text-right tabular-nums">
                          {formatCount(group.memberCount)}
                        </Td>
                        <Td className="max-w-72 wrap-break-word">
                          {autoJoinText(group) ?? <span className="text-quiet">Off</span>}
                        </Td>
                        <Td>
                          <Time value={group.createTime} />
                        </Td>
                      </Row>
                    ))}
                  </tbody>
                </Table>
                <LoadMore query={groups} />
              </>
            );
          }}
        </QueryView>
      </Section>

      <GroupDialog
        open={creating}
        group={null}
        parent={project.name}
        onClose={() => setCreating(false)}
        onCreated={async (group) => {
          setCreating(false);
          await navigate(lastSegment(group.name));
          toast.success(`${group.displayName} created. Add its first group members.`);
        }}
      />
    </>
  );
}
