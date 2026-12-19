package upstream

import "context"

const (
	discordAuthorize = "https://discord.com/oauth2/authorize"
	discordToken     = "https://discord.com/api/oauth2/token"
	discordUser      = "https://discord.com/api/users/@me"
)

type discord struct{}

func (discord) authorization(Provider) (authorization, error) {
	return authorization{endpoint: discordAuthorize, scopes: []string{"identify", "email"}}, nil
}

func (discord) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	tok, err := s.token(ctx, tokenRequest{
		client:   s.fixed,
		endpoint: discordToken,
		auth:     authPost,
		clientID: p.ClientID,
		secret:   p.ClientSecret,
		callback: callback,
		code:     code,
		verifier: secrets.Verifier,
	})
	if err != nil {
		return Identity{}, err
	}
	if tok.AccessToken == "" {
		return Identity{}, invalid("the token response carried no access_token")
	}
	var user map[string]any
	if err := s.getJSON(ctx, s.fixed, discordUser, tok.AccessToken, &user); err != nil {
		return Identity{}, err
	}
	return Identity{
		Subject:       claimString(user, "id"),
		Email:         claimString(user, "email"),
		EmailVerified: claimTrue(user, "verified"),
		Claims:        user,
	}, nil
}
