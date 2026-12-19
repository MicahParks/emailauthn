from emailauthn.v1.project_config_service_pb import GetProjectConfigRequest

response = client.project_config.get_project_config(GetProjectConfigRequest())
print(response.project_config.product_name)
