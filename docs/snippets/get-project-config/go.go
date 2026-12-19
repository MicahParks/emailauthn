response, err := client.ProjectConfig.GetProjectConfig(ctx, &emailauthnv1.GetProjectConfigRequest{})
if err != nil {
	return err
}
config := response.GetProjectConfig()
