package upstream

import (
	"context"
	"net/http"
	"strconv"
)

const (
	githubAuthorize = "https://github.com/login/oauth/authorize"
	githubToken     = "https://github.com/login/oauth/access_token"
	githubUser      = "https://api.github.com/user"
	githubEmails    = "https://api.github.com/user/emails"
)

type github struct{}

type githubEmail struct {
	Email    string `json:"email"`
	Primary  bool   `json:"primary"`
	Verified bool   `json:"verified"`
}

func (github) authorization(Provider) (authorization, error) {
	return authorization{endpoint: githubAuthorize, scopes: []string{"read:user", "user:email"}}, nil
}

func (github) exchange(ctx context.Context, s *Service, p Provider, callback, code string, secrets Secrets) (Identity, error) {
	tok, err := s.token(ctx, tokenRequest{
		client:   s.fixed,
		endpoint: githubToken,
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
	if err := s.github(ctx, githubUser, tok.AccessToken, &user); err != nil {
		return Identity{}, err
	}
	var emails []githubEmail
	if err := s.github(ctx, githubEmails, tok.AccessToken, &emails); err != nil {
		return Identity{}, err
	}
	id := Identity{Claims: user}
	if n, ok := user["id"].(float64); ok && n > 0 {
		id.Subject = strconv.FormatInt(int64(n), 10)
	}
	listed := make([]any, 0, len(emails))
	for _, e := range emails {
		listed = append(listed, map[string]any{"email": e.Email, "primary": e.Primary, "verified": e.Verified})
		if e.Primary {
			id.Email, id.EmailVerified = e.Email, e.Verified
		}
	}
	user["emails"] = listed
	return id, nil
}

func (s *Service) github(ctx context.Context, target, bearer string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Authorization", "Bearer "+bearer)
	return s.do(s.fixed, req, out)
}
