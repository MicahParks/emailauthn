import com.emailauthn.v1.getProjectConfigRequest

val response = emailAuthn.projectConfig.getProjectConfig(
    getProjectConfigRequest {},
).getOrThrow()
println(response.projectConfig.productName)
