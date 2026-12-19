import { useQuery } from "@connectrpc/connect-query";
import { Outlet, useParams } from "react-router";
import { projectName } from "~/api/names";
import { isUnanswerable } from "~/api/transport";
import { projectContext, useProjects } from "~/dashboard/context";
import { projectNav } from "~/dashboard/nav";
import { Shell } from "~/dashboard/Shell";
import { ProjectService } from "~/gen/emailauthn/admin/v1/project_service_pb";
import { Failed, Loading } from "~/ui/Query";
import Missing from "./missing";

export default function ProjectLayout() {
  const projectId = useParams().project ?? "";
  const project = useQuery(ProjectService.method.getProject, { name: projectName(projectId) });
  const projects = useProjects();

  if (isUnanswerable(project.error)) return <Missing />;
  const current = project.data?.project;
  let body = <Loading rows={4} />;
  if (current) {
    body = <Outlet context={projectContext(current)} />;
  } else if (project.error) {
    body = <Failed error={project.error} retry={project.refetch} />;
  }
  return (
    <Shell groups={projectNav(projectId)} project={current} projects={projects.projects}>
      {body}
    </Shell>
  );
}
