import "@awesome.me/webawesome-pro/dist/components/button/button.js";
import { useQuery } from "@connectrpc/connect-query";
import { faPen } from "@fortawesome/sharp-regular-svg-icons/faPen";
import { faPeopleGroup } from "@fortawesome/sharp-regular-svg-icons/faPeopleGroup";
import { faTrash } from "@fortawesome/sharp-regular-svg-icons/faTrash";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { useState } from "react";
import { useParams } from "react-router";
import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { autoJoinText } from "~/data/groups";
import { ProjectGroupService } from "~/gen/emailauthn/admin/v1/group_service_pb";
import type { Group } from "~/gen/emailauthn/v1/group_pb";
import { DeleteGroup } from "~/project/DeleteGroup";
import { GroupMembers } from "~/project/GroupMembers";
import { CopyValue } from "~/ui/CopyValue";
import { useChangedElsewhere } from "~/ui/Failure";
import { GroupDialog } from "~/ui/GroupDialog";
import { Definition, PageHeader, Section } from "~/ui/Page";
import { ResourcePage } from "~/ui/ResourcePage";
import { Moment } from "~/ui/Time";

function GroupDetail({ group }: { group: Group }) {
  const { project, canDevelop } = useProject();
  const [editing, setEditing] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const changed = useChangedElsewhere("This group");
  const joins = autoJoinText(group);

  return (
    <>
      <PageHeader
        title={<span className="wrap-break-word">{group.displayName}</span>}
        description={group.description || undefined}
        actions={
          canDevelop && (
            <>
              <wa-button appearance="outlined" onClick={() => setEditing(true)}>
                <FontAwesomeIcon slot="start" icon={faPen} />
                Edit
              </wa-button>
              <wa-button appearance="outlined" variant="danger" onClick={() => setDeleting(true)}>
                <FontAwesomeIcon slot="start" icon={faTrash} />
                Delete
              </wa-button>
            </>
          )
        }
      />

      {changed.notice}
      <Section title="Details">
        <dl className="-my-3 divide-y divide-line">
          <Definition term="ID in the groups claim">
            <CopyValue value={lastSegment(group.name)} label="group ID" />
          </Definition>
          <Definition term="Automatic membership">
            {joins ? (
              `${joins}, when they are created.`
            ) : (
              <span className="text-quiet">
                Off. Group members are added by hand or by your backend.
              </span>
            )}
          </Definition>
          <Definition term="Created">
            <Moment value={group.createTime} />
          </Definition>
        </dl>
      </Section>

      <GroupMembers group={group} />

      <GroupDialog
        open={editing}
        group={group}
        parent={project.name}
        onClose={() => setEditing(false)}
      />
      <DeleteGroup
        open={deleting}
        group={group}
        onClose={() => setDeleting(false)}
        onStale={changed.onError}
      />
    </>
  );
}

export default function ProjectGroup() {
  const { project } = useProject();
  const params = useParams();
  const group = useQuery(ProjectGroupService.method.getProjectGroup, {
    name: `${project.name}/groups/${params.group}`,
  });

  return (
    <ResourcePage
      to="../groups"
      label="Groups"
      query={group}
      missing={{
        icon: faPeopleGroup,
        title: "Group not found",
        back: "Back to groups",
        text: "No group with this ID exists in this project. It may have been deleted.",
      }}
    >
      {(data) => data.group && <GroupDetail group={data.group} />}
    </ResourcePage>
  );
}
