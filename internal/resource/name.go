package resource

import (
	"fmt"
	"slices"
	"strings"
	"uuid"
)

const (
	User                = "projects/{project}/users/{user}"
	UserSession         = "projects/{project}/users/{user}/sessions/{session}"
	UserEmail           = "projects/{project}/users/{user}/emails/{user_email}"
	UserTotpFactor      = "projects/{project}/users/{user}/totpFactor"
	Passkey             = "projects/{project}/users/{user}/passkeys/{passkey}"
	PasskeyRegistration = "projects/{project}/users/{user}/passkeyRegistrations/{passkey_registration}"
	SocialIdentity      = "projects/{project}/users/{user}/socialIdentities/{social_identity}"
	Flow                = "projects/{project}/flows/{flow}"
	Group               = "projects/{project}/groups/{group}"
	ProjectConfig       = "projects/{project}/projectConfig"
	SignInPolicy        = "projects/{project}/signInPolicy"
	SocialProvider      = "projects/{project}/socialProviders/{social_provider}"
	SocialProviderTest  = "projects/{project}/socialProviders/{social_provider}/tests/{test}"
	Event               = "events/{event}"
	Account             = "accounts/{account}"
	PersonalAccessToken = "accounts/{account}/personalAccessTokens/{personal_access_token}"
	SignIn              = "signIns/{sign_in}"
	Connection          = "connections/{connection}"
	Authorization       = "authorizations/{authorization}"
	Project             = "projects/{project}"
	Member              = "projects/{project}/members/{member}"
	Invitation          = "projects/{project}/invitations/{invitation}"
	EmailProvider       = "projects/{project}/emailProvider"
	Branding            = "projects/{project}/branding"
	AbuseRules          = "projects/{project}/abuseRules"
	DomainCheck         = "projects/{project}/domainCheck"
	TemplateCopy        = "projects/{project}/templateCopies/{template_copy}"
	Suppression         = "projects/{project}/suppressions/{suppression}"
	ApiKey              = "projects/{project}/apiKeys/{api_key}"
	SigningKey          = "projects/{project}/signingKeys/{signing_key}"
	EmailMessage        = "projects/{project}/emailMessages/{email_message}"
	WebhookEndpoint     = "projects/{project}/webhookEndpoints/{webhook_endpoint}"
	WebhookDelivery     = "projects/{project}/webhookEndpoints/{webhook_endpoint}/deliveries/{delivery}"
	OidcClient          = "projects/{project}/oidcClients/{oidc_client}"
	OidcClientSecret    = "projects/{project}/oidcClients/{oidc_client}/secrets/{secret}"
	Login               = "logins/{login}"
	Logout              = "logouts/{logout}"
)

var textSegments = []string{"{template_copy}", "{social_provider}"}

type ID struct {
	UUID uuid.UUID
	Text string
}

func Format(pattern string, ids ...any) string {
	segments := strings.Split(pattern, "/")
	next := 0
	for i, s := range segments {
		if !isVariable(s) {
			continue
		}
		if next >= len(ids) {
			panic(fmt.Sprintf("resource: %s needs more than %d IDs", pattern, len(ids)))
		}
		segments[i] = fmt.Sprint(ids[next])
		next++
	}
	if next != len(ids) {
		panic(fmt.Sprintf("resource: %s takes %d IDs, got %d", pattern, next, len(ids)))
	}
	return strings.Join(segments, "/")
}

func Parse(pattern, name string) ([]ID, error) {
	want := strings.Split(pattern, "/")
	got := strings.Split(name, "/")
	if len(want) != len(got) {
		return nil, fmt.Errorf("%q is not shaped like %s", name, pattern)
	}
	var ids []ID
	for i, w := range want {
		if !isVariable(w) {
			if w != got[i] {
				return nil, fmt.Errorf("%q is not shaped like %s", name, pattern)
			}
			continue
		}
		id := ID{Text: got[i]}
		if slices.Contains(textSegments, w) {
			if got[i] == "" {
				return nil, fmt.Errorf("%q has an empty %s", name, w)
			}
		} else {
			u, err := ParseID(got[i])
			if err != nil {
				return nil, fmt.Errorf("%q has a malformed %s", name, w)
			}
			id.UUID = u
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func ParseID(text string) (uuid.UUID, error) {
	u, err := uuid.Parse(text)
	if err != nil {
		return uuid.UUID{}, err
	}
	if u.String() != text {
		return uuid.UUID{}, fmt.Errorf("%q is not a lowercase hyphenated UUID", text)
	}
	return u, nil
}

func isVariable(segment string) bool {
	return strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}")
}
