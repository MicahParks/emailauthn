import { lastSegment } from "~/api/names";
import { useProject } from "~/dashboard/context";
import { SecurityLog } from "~/security/SecurityLog";

export default function ProjectSecurity() {
  const { project } = useProject();
  return (
    <SecurityLog
      title="Security"
      description="Every sign-in, credential change, email, and settings change in this project, newest first: who did it, to what, from where."
      parent={project.name}
      project={project.name}
      scope={lastSegment(project.name)}
      empty="Each sign-in, each change to a user's credentials, and each change to this project's settings is logged here as it happens."
    />
  );
}
