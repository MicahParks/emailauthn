let response = client
    .project_config
    .get_project_config(v1::GetProjectConfigRequest::default())
    .await?
    .into_owned();
let config = response.project_config;
