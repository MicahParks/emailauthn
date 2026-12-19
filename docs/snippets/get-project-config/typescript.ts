const { projectConfig } = await client.projectConfig.getProjectConfig({});
console.log(projectConfig?.productName);
