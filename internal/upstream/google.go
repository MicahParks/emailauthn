package upstream

import "context"

const (
	googleIssuer    = "https://accounts.google.com"
	googleAuthorize = "https://accounts.google.com/o/oauth2/v2/auth"
)

type google struct{}

func (google) authorization(Provider) (authorization, error) {
	return authorization{endpoint: googleAuthorize, scopes: []string{"openid", "email"}, nonce: true}, nil
}

func (google) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	claims, err := s.oidcCode(ctx, p, callback, code, secrets, oidcExchange{
		client:  s.fixed,
		issuer:  googleIssuer,
		issuers: []string{googleIssuer, "accounts.google.com"},
	})
	if err != nil {
		return Identity{}, err
	}
	return identityOf(claims, claimTrue(claims, "email_verified")), nil
}
