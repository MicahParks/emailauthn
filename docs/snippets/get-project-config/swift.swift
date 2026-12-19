let config = try await emailauthn.projectConfig.getProjectConfig(
    request: .init()
).result.get().projectConfig
print(config.productName)
