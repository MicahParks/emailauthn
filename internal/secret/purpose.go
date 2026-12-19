package secret

const (
	PurposeSigningKey           = "signing-key"
	PurposeRefreshSeed          = "refresh-seed"
	PurposeEmailProvider        = "email-provider"
	PurposeCaptchaSecret        = "captcha-secret"
	PurposeWebhookSecret        = "webhook-secret"
	PurposeOauthSeed            = "oauth-seed"
	PurposeChallengeCode        = "challenge-code"
	PurposePasswordHash         = "password-hash"
	PurposeTotpSecret           = "totp-secret"
	PurposeSocialProviderSecret = "social-provider-secret"
	PurposeUpstreamFlow         = "upstream-flow"
	PurposeFlowToken            = "flow-token"
	PurposeCreateResponse       = "create-response"
	PurposeInstanceConfig       = "instance-config"
)
