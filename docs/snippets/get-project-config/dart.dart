final response = await client.projectConfig.getProjectConfig(
  GetProjectConfigRequest(),
);
print(response.projectConfig.productName);
