package signing_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/resource"
	"github.com/MicahParks/emailauthn/internal/signing"
	"github.com/MicahParks/emailauthn/internal/webhook"
)

func TestSDKVectors(t *testing.T) {
	out := os.Getenv("SDK_VECTORS_OUT")
	if out == "" {
		t.Skip("SDK_VECTORS_OUT is not set")
	}
	const (
		project      = "0195c2de-7c4a-7000-8000-00000000e001"
		otherProject = "0195c2de-7c4a-7000-8000-00000000e002"
		client       = "0195c2de-7c4a-7000-8000-00000000f001"
		issuer       = "https://auth.example.com/api/projects/" + project
		localIssuer  = "http://127.0.0.1:18473/api/projects/" + project
		user         = "0195c2de-7c4a-7000-8000-00000000a001"
		session      = "0195c2de-7c4a-7000-8000-00000000b001"
		rsaKID       = "0195c2de-7c4a-7000-8000-00000000c001"
		edKID        = "0195c2de-7c4a-7000-8000-00000000c002"
		rotatedKID   = "0195c2de-7c4a-7000-8000-00000000c003"
		otherKID     = "0195c2de-7c4a-7000-8000-00000000c004"
		ecKID        = "0195c2de-7c4a-7000-8000-00000000c005"
		groupA       = "0195c2de-7c4a-7000-8000-000000001001"
		groupB       = "0195c2de-7c4a-7000-8000-000000001002"
	)
	issued := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := issued.Add(time.Minute)
	expires := issued.Add(15 * time.Minute)
	longLived := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)

	generate := func(alg signing.Algorithm, kid string) (signing.Key, json.RawMessage) {
		der, public, err := signing.Generate(alg, kid)
		if err != nil {
			t.Fatal(err)
		}
		key, err := signing.ParsePrivate(kid, alg, der)
		if err != nil {
			t.Fatal(err)
		}
		return key, public
	}
	rsaKey, rsaJWK := generate(signing.RS256, rsaKID)
	ecKey, ecJWK := generate(signing.ES256, ecKID)
	edKey, edJWK := generate(signing.EdDSA, edKID)
	rotatedKey, rotatedJWK := generate(signing.RS256, rotatedKID)
	otherKey, _ := generate(signing.RS256, otherKID)
	forgedKey, _ := generate(signing.RS256, rsaKID)

	sign := func(key signing.Key, typ string, c map[string]any) string {
		token, err := signing.Sign(key, typ, c)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	access := func(key signing.Key, c map[string]any) string {
		return sign(key, signing.TypeAccess, c)
	}
	without := func(parameter string, key signing.Key, c map[string]any) string {
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims(c))
		token.Header["kid"] = key.ID
		token.Header["typ"] = signing.TypeAccess
		delete(token.Header, parameter)
		signed, err := token.SignedString(key.Signer)
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	tokens := func(issuer string, expires time.Time) map[string]string {
		claims := func(mutate func(map[string]any)) map[string]any {
			c := map[string]any{
				"iss":            issuer,
				"sub":            user,
				"aud":            project,
				"client_id":      project,
				"sid":            session,
				"jti":            "0195c2de-7c4a-7000-8000-00000000d101",
				"auth_time":      issued.Unix(),
				"acr":            "aal1",
				"amr":            []string{"email"},
				"email":          "ada@example.com",
				"email_verified": true,
				"iat":            issued.Unix(),
				"exp":            expires.Unix(),
			}
			if mutate != nil {
				mutate(c)
			}
			return c
		}
		hs256 := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims(claims(nil)))
		hs256.Header["kid"] = rsaKID
		hs256.Header["typ"] = signing.TypeAccess
		hsToken, err := hs256.SignedString([]byte(rsaJWK))
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{
			"rs256": access(rsaKey, claims(nil)),
			"es256": access(ecKey, claims(nil)),
			"eddsa": access(edKey, claims(nil)),
			"customClaims": access(rsaKey, claims(func(c map[string]any) {
				c["claims"] = map[string]any{"role": "admin", "plan": map[string]any{"seats": 5}}
				c["email_verified"] = false
				c["groups"] = []string{groupA, groupB}
				c["external_id"] = "customer-42"
				c["acr"] = "aal2"
				c["amr"] = []string{"pwd", "otp", "mfa"}
			})),
			"arrayAudience": access(rsaKey, claims(func(c map[string]any) {
				c["aud"] = []string{project, client}
				c["client_id"] = client
				c["scope"] = "openid email"
			})),
			"applicationAtJwt": sign(rsaKey, "application/at+jwt", claims(nil)),
			"expired": access(rsaKey, claims(func(c map[string]any) {
				c["iat"] = issued.Add(-time.Hour).Unix()
				c["exp"] = issued.Add(-45 * time.Minute).Unix()
			})),
			"noExpiry": access(rsaKey, claims(func(c map[string]any) {
				delete(c, "exp")
			})),
			"wrongIssuer": access(rsaKey, claims(func(c map[string]any) {
				c["iss"] = strings.TrimSuffix(issuer, project) + otherProject
			})),
			"wrongAudience": access(rsaKey, claims(func(c map[string]any) {
				c["aud"] = otherProject
			})),
			"wrongArrayAudience": access(rsaKey, claims(func(c map[string]any) {
				c["aud"] = []string{otherProject, client}
				c["client_id"] = client
			})),
			"forgedSignature": access(forgedKey, claims(nil)),
			"hs256":           hsToken,
			"rotatedKey":      access(rotatedKey, claims(nil)),
			"unknownKey":      access(otherKey, claims(nil)),
			"wrongType":       sign(rsaKey, signing.TypeIDToken, claims(nil)),
			"noType":          without("typ", rsaKey, claims(nil)),
			"noKeyId":         without("kid", rsaKey, claims(nil)),
			"idToken": sign(rsaKey, signing.TypeIDToken, map[string]any{
				"iss":            issuer,
				"sub":            user,
				"aud":            client,
				"azp":            client,
				"sid":            session,
				"auth_time":      issued.Unix(),
				"acr":            "aal1",
				"amr":            []string{"email"},
				"nonce":          "n-0S6_WzA2Mj",
				"email":          "ada@example.com",
				"email_verified": true,
				"iat":            issued.Unix(),
				"exp":            expires.Unix(),
			}),
		}
	}

	const (
		nameProject = "0195f0a4-4a3b-7c1d-8e0f-2a3b4c5d6e7f"
		nameUser    = "0195f0a4-5b4c-7d2e-9f10-3a4b5c6d7e8f"
		nameSession = "0195f0a4-6c5d-7e3f-8a21-4b5c6d7e8f90"
	)
	userName := resource.Format(resource.User, nameProject, nameUser)
	sessionName := resource.Format(resource.UserSession, nameProject, nameUser, nameSession)
	invalidUserNames := []string{
		"",
		"users/" + nameUser,
		"projects/" + nameProject + "/users/",
		"projects/" + nameProject + "/users/abc",
		"projects/" + nameProject + "/users/" + nameUser[:35] + "g",
		"projects/" + nameProject + "/users/" + strings.ToUpper(nameUser),
		"projects/" + nameProject + "/users/0195f0a4-5b4C-7d2e-9f10-3a4b5c6d7e8f",
		"projects/" + nameProject + "/users/{" + nameUser + "}",
		"projects/" + nameProject + "/users/urn:uuid:" + nameUser,
		"projects/" + nameProject + "/users/" + strings.ReplaceAll(nameUser, "-", ""),
		"projects/" + nameProject + "/sessions/" + nameUser,
		"projects//users/" + nameUser,
		"projects/abc/users/" + nameUser,
		"projects/" + strings.ToUpper(nameProject) + "/users/" + nameUser,
		"project/" + nameProject + "/users/" + nameUser,
		"/" + userName,
		userName + "/",
		userName + "\n",
		" " + userName,
		sessionName,
	}
	invalidSessionNames := []string{
		"",
		userName,
		"users/" + nameUser + "/sessions/" + nameSession,
		userName + "/sessions/",
		userName + "/session/" + nameSession,
		"projects/" + nameProject + "/users/abc/sessions/" + nameSession,
		userName + "/sessions/abc",
		"projects/" + nameProject + "/users//sessions/" + nameSession,
		"projects/abc/users/" + nameUser + "/sessions/" + nameSession,
		userName + "/sessions/" + strings.ToUpper(nameSession),
		sessionName + "/x",
		sessionName + "/",
		"/" + sessionName,
	}
	if _, err := resource.Parse(resource.User, userName); err != nil {
		t.Fatal(err)
	}
	if _, err := resource.Parse(resource.UserSession, sessionName); err != nil {
		t.Fatal(err)
	}
	for _, name := range invalidUserNames {
		if _, err := resource.Parse(resource.User, name); err == nil {
			t.Fatalf("the server accepts the user name %q", name)
		}
	}
	for _, name := range invalidSessionNames {
		if _, err := resource.Parse(resource.UserSession, name); err == nil {
			t.Fatalf("the server accepts the session name %q", name)
		}
	}

	metadata, err := structpb.NewStruct(map[string]any{"plan": "pro"})
	if err != nil {
		t.Fatal(err)
	}
	endUser := resource.Format(resource.User, project, user)
	event := emailauthnv1.Event_builder{
		Name:       proto.String("events/0195c2de-7c4a-7000-8000-00000000d001"),
		Type:       emailauthnv1.EventType_EVENT_TYPE_SESSION_CREATED.Enum(),
		CreateTime: timestamppb.New(issued),
		Project:    proto.String(resource.Format(resource.Project, project)),
		Email:      proto.String("ada@example.com"),
		EndUser:    proto.String(endUser),
		User: emailauthnv1.User_builder{
			Name:            proto.String(endUser),
			Email:           proto.String("ada@example.com"),
			EmailVerifyTime: timestamppb.New(issued),
			ExternalId:      proto.String("customer-42"),
			Metadata:        metadata,
			CreateTime:      timestamppb.New(issued),
			UpdateTime:      timestamppb.New(issued),
			LastSignInTime:  timestamppb.New(issued),
		}.Build(),
		Session: emailauthnv1.Session_builder{
			Name:            proto.String(resource.Format(resource.UserSession, project, user, session)),
			CreateTime:      timestamppb.New(issued),
			LastRefreshTime: timestamppb.New(issued),
			ExpireTime:      timestamppb.New(issued.Add(30 * 24 * time.Hour)),
			IpAddress:       proto.String("203.0.113.7"),
			UserAgent:       proto.String("vector/1.0"),
		}.Build(),
	}.Build()
	body, err := protojson.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	const secret = "whsec_sdk_test_vector_not_a_real_secret"
	header := webhook.Sign(secret, now, body)
	if !webhook.Verify(secret, header, body, now, 5*time.Minute) {
		t.Fatal("backend rejects its own signature")
	}

	vectors := map[string]any{
		"issuer":      issuer,
		"project":     project,
		"client":      client,
		"user":        user,
		"session":     session,
		"groups":      []string{groupA, groupB},
		"now":         now.Unix(),
		"jwks":        map[string]any{"keys": []json.RawMessage{rsaJWK, ecJWK, edJWK}},
		"rotatedJwks": map[string]any{"keys": []json.RawMessage{rsaJWK, ecJWK, edJWK, rotatedJWK}},
		"tokens":      tokens(issuer, expires),
		"local": map[string]any{
			"issuer": localIssuer,
			"tokens": tokens(localIssuer, longLived),
		},
		"names": map[string]any{
			"project":             nameProject,
			"user":                nameUser,
			"session":             nameSession,
			"userName":            userName,
			"sessionName":         sessionName,
			"invalidUserNames":    invalidUserNames,
			"invalidSessionNames": invalidSessionNames,
		},
		"webhook": map[string]any{
			"secret":                secret,
			"timestamp":             now.Unix(),
			"body":                  string(body),
			"header":                header,
			"headerFromOtherSecret": webhook.Sign("whsec_another_secret", now, body),
		},
	}
	encoded, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
