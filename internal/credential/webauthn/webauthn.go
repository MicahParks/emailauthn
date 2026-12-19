package webauthn

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/secret"
)

const (
	MaxPerUser       = 20
	CeremonyLifetime = 5 * time.Minute
	challengeSize    = 32
)

var algorithms = []protocol.CredentialParameter{
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgES256},
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgEdDSA},
	{Type: protocol.PublicKeyCredentialType, Algorithm: webauthncose.AlgRS256},
}

type RelyingParty struct {
	ID      string
	Name    string
	Origins []string
}

type User struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
}

func UserOf(u sqlc.EndUser) User {
	return User{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
}

type Use struct {
	Presented    uint32
	SignCount    uint32
	UserVerified bool
	BackedUp     bool
	Regressed    bool
}

type NewCredential struct {
	ID             []byte
	PublicKey      []byte
	Algorithm      int32
	AAGUID         *uuid.UUID
	Transports     []string
	BackupEligible bool
	BackedUp       bool
	UserVerified   bool
}

type Assertion struct {
	CredentialID []byte
	UserHandle   []byte
	Origin       string
	parsed       *protocol.ParsedCredentialAssertionData
}

type Registration struct {
	Origin string
	parsed *protocol.ParsedCredentialCreationData
}

func NewChallenge() []byte {
	return secret.Bytes(challengeSize)
}

func ValidRPID(id string) bool {
	return protocol.ValidateRPID(id) == nil && !strings.ContainsAny(id, ":/")
}

func invalid(format string, args ...any) error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_INVALID, format, args...)
}

func registrationInvalid(format string, args ...any) error {
	return apierr.New(connect.CodeInvalidArgument, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_REGISTRATION_INVALID, format, args...)
}

func originNotAllowed(origin string) error {
	return apierr.New(connect.CodePermissionDenied, emailauthnv1.ErrorReason_ERROR_REASON_PASSKEY_ORIGIN_NOT_ALLOWED,
		"%q is neither the sign-in page nor an allowed origin of this project; add it in the dashboard", origin)
}

func detail(err error) string {
	var perr *protocol.Error
	if errors.As(err, &perr) && perr.Details != "" {
		return perr.Details
	}
	return err.Error()
}

func (rp RelyingParty) allows(origin string) bool {
	got, err := url.Parse(origin)
	if err != nil || got.Host == "" {
		return false
	}
	for _, allowed := range rp.Origins {
		want, err := url.Parse(allowed)
		if err != nil {
			continue
		}
		if strings.EqualFold(want.Scheme, got.Scheme) && strings.EqualFold(want.Host, got.Host) {
			return true
		}
	}
	return false
}

func (rp RelyingParty) library() (*gowebauthn.WebAuthn, error) {
	if !ValidRPID(rp.ID) {
		return nil, fmt.Errorf("relying party ID %q is not a domain", rp.ID)
	}
	return gowebauthn.New(&gowebauthn.Config{
		RPID:                  rp.ID,
		RPDisplayName:         rp.Name,
		RPOrigins:             rp.Origins,
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationPreferred,
		},
	})
}

func descriptors(passkeys []sqlc.Passkey) []protocol.CredentialDescriptor {
	out := make([]protocol.CredentialDescriptor, len(passkeys))
	for i, p := range passkeys {
		transports := make([]protocol.AuthenticatorTransport, len(p.Transports))
		for j, t := range p.Transports {
			transports[j] = protocol.AuthenticatorTransport(t)
		}
		out[i] = protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: p.CredentialID, Transport: transports}
	}
	return out
}

func (rp RelyingParty) RequestOptions(challenge []byte, allow []sqlc.Passkey) string {
	out, _ := json.Marshal(protocol.PublicKeyCredentialRequestOptions{
		Challenge:          challenge,
		Timeout:            int(CeremonyLifetime.Milliseconds()),
		RelyingPartyID:     rp.ID,
		AllowedCredentials: descriptors(allow),
		UserVerification:   protocol.VerificationPreferred,
	})
	return string(out)
}

func (rp RelyingParty) CreationOptions(challenge []byte, u User, exclude []sqlc.Passkey) string {
	display := u.DisplayName
	if display == "" {
		display = u.Email
	}
	out, _ := json.Marshal(protocol.PublicKeyCredentialCreationOptions{
		RelyingParty: protocol.RelyingPartyEntity{ID: rp.ID, CredentialEntity: protocol.CredentialEntity{Name: rp.Name}},
		User: protocol.UserEntity{
			ID:               protocol.URLEncodedBase64(u.ID[:]),
			DisplayName:      display,
			CredentialEntity: protocol.CredentialEntity{Name: u.Email},
		},
		Challenge:             challenge,
		Parameters:            algorithms,
		Timeout:               int(CeremonyLifetime.Milliseconds()),
		CredentialExcludeList: descriptors(exclude),
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationPreferred,
		},
		Attestation: protocol.PreferNoAttestation,
	})
	return string(out)
}

func ParseAssertion(raw string) (*Assertion, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(raw))
	if err != nil {
		return nil, invalid("passkey_assertion is not a PublicKeyCredential: %s", detail(err))
	}
	return &Assertion{
		CredentialID: parsed.RawID,
		UserHandle:   parsed.Response.UserHandle,
		Origin:       parsed.Response.CollectedClientData.Origin,
		parsed:       parsed,
	}, nil
}

func ParseRegistration(raw string) (*Registration, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(raw))
	if err != nil {
		return nil, registrationInvalid("the credential is not a PublicKeyCredential: %s", detail(err))
	}
	return &Registration{Origin: parsed.Response.CollectedClientData.Origin, parsed: parsed}, nil
}

type webauthnUser struct {
	user  User
	creds []gowebauthn.Credential
}

func (u webauthnUser) WebAuthnID() []byte {
	return u.user.ID[:]
}

func (u webauthnUser) WebAuthnName() string {
	return u.user.Email
}

func (u webauthnUser) WebAuthnDisplayName() string {
	return u.user.DisplayName
}

func (u webauthnUser) WebAuthnCredentials() []gowebauthn.Credential {
	return u.creds
}

func stored(p sqlc.Passkey) gowebauthn.Credential {
	flags := protocol.FlagUserPresent
	if p.BackupEligible {
		flags |= protocol.FlagBackupEligible
	}
	if p.BackedUp {
		flags |= protocol.FlagBackupState
	}
	var aaguid []byte
	if p.Aaguid != nil {
		aaguid = p.Aaguid[:]
	}
	return gowebauthn.Credential{
		ID:                p.CredentialID,
		PublicKey:         p.PublicKey,
		AttestationType:   "none",
		AttestationFormat: "none",
		Flags:             gowebauthn.NewCredentialFlags(flags),
		Authenticator:     gowebauthn.Authenticator{AAGUID: aaguid, SignCount: uint32(p.SignCount)},
	}
}

func encodeChallenge(challenge []byte) string {
	return base64.RawURLEncoding.EncodeToString(challenge)
}

func (rp RelyingParty) VerifyAssertion(challenge []byte, a *Assertion, owner User, p sqlc.Passkey, allowList []sqlc.Passkey) (Use, error) {
	if !rp.allows(a.Origin) {
		return Use{}, originNotAllowed(a.Origin)
	}
	if len(allowList) == 0 && len(a.UserHandle) == 0 {
		return Use{}, invalid("this passkey returned no user handle; it is not a discoverable credential")
	}
	if p.UserID != owner.ID || p.RpID != rp.ID {
		return Use{}, invalid("this passkey does not belong to this sign-in")
	}
	lib, err := rp.library()
	if err != nil {
		return Use{}, err
	}
	allowed := make([][]byte, len(allowList))
	for i, c := range allowList {
		allowed[i] = c.CredentialID
	}
	session := gowebauthn.SessionData{
		Challenge:            encodeChallenge(challenge),
		RelyingPartyID:       rp.ID,
		UserID:               owner.ID[:],
		AllowedCredentialIDs: allowed,
		UserVerification:     protocol.VerificationPreferred,
	}
	creds := []gowebauthn.Credential{stored(p)}
	if len(allowList) > 0 {
		creds = make([]gowebauthn.Credential, len(allowList))
		for i, c := range allowList {
			creds[i] = stored(c)
		}
	}
	if _, err := lib.ValidateLogin(webauthnUser{user: owner, creds: creds}, session, a.parsed); err != nil {
		return Use{}, invalid("this passkey could not be verified: %s", detail(err))
	}
	data := a.parsed.Response.AuthenticatorData
	presented, prior := data.Counter, uint32(p.SignCount)
	return Use{
		Presented:    presented,
		SignCount:    max(presented, prior),
		UserVerified: data.Flags.HasUserVerified(),
		BackedUp:     data.Flags.HasBackupState(),
		Regressed:    (presented != 0 || prior != 0) && presented <= prior,
	}, nil
}

func (rp RelyingParty) VerifyRegistration(challenge []byte, r *Registration, u User) (NewCredential, error) {
	if !rp.allows(r.Origin) {
		return NewCredential{}, originNotAllowed(r.Origin)
	}
	lib, err := rp.library()
	if err != nil {
		return NewCredential{}, err
	}
	session := gowebauthn.SessionData{
		Challenge:        encodeChallenge(challenge),
		RelyingPartyID:   rp.ID,
		UserID:           u.ID[:],
		UserVerification: protocol.VerificationPreferred,
		CredParams:       algorithms,
	}
	cred, err := lib.CreateCredential(webauthnUser{user: u}, session, r.parsed)
	if err != nil {
		return NewCredential{}, registrationInvalid("the passkey could not be registered: %s", detail(err))
	}
	alg, err := algorithm(cred.PublicKey)
	if err != nil {
		return NewCredential{}, registrationInvalid("the passkey's public key is not ES256, EdDSA, or RS256")
	}
	out := NewCredential{
		ID:             cred.ID,
		PublicKey:      cred.PublicKey,
		Algorithm:      alg,
		BackupEligible: cred.Flags.BackupEligible,
		BackedUp:       cred.Flags.BackupState,
		UserVerified:   cred.Flags.UserVerified,
		Transports:     make([]string, 0, len(r.parsed.Response.Transports)),
	}
	if len(cred.Authenticator.AAGUID) == 16 {
		var id uuid.UUID
		copy(id[:], cred.Authenticator.AAGUID)
		if id != (uuid.UUID{}) {
			out.AAGUID = &id
		}
	}
	for _, t := range r.parsed.Response.Transports {
		out.Transports = append(out.Transports, string(t))
	}
	return out, nil
}

func algorithm(publicKey []byte) (int32, error) {
	key, err := webauthncose.ParsePublicKey(publicKey)
	if err != nil {
		return 0, err
	}
	var alg int64
	switch k := key.(type) {
	case webauthncose.EC2PublicKeyData:
		alg = k.Algorithm
	case webauthncose.OKPPublicKeyData:
		alg = k.Algorithm
	case webauthncose.RSAPublicKeyData:
		alg = k.Algorithm
	default:
		return 0, errors.New("unsupported key type")
	}
	for _, a := range algorithms {
		if int64(a.Algorithm) == alg {
			return int32(alg), nil
		}
	}
	return 0, fmt.Errorf("algorithm %d is not offered", alg)
}
