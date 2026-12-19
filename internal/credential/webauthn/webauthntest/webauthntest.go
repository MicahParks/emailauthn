package webauthntest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

const (
	flagUP = 1 << 0
	flagUV = 1 << 2
	flagBE = 1 << 3
	flagBS = 1 << 4
	flagAT = 1 << 6
)

var b64 = base64.RawURLEncoding

type Authenticator struct {
	AAGUID       uuid.UUID
	Key          *ecdsa.PrivateKey
	CredentialID []byte
	UserHandle   []byte
	Counter      uint32
	Counting     bool
	UV           bool
	BE           bool
	BS           bool
	Transports   []string
	OmitHandle   bool
}

func New(aaguid uuid.UUID) *Authenticator {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	id := make([]byte, 32)
	_, _ = rand.Read(id)
	return &Authenticator{AAGUID: aaguid, Key: key, CredentialID: id, UV: true, Transports: []string{"internal", "hybrid"}}
}

type creationOptions struct {
	RP struct {
		ID string `json:"id"`
	} `json:"rp"`
	User struct {
		ID string `json:"id"`
	} `json:"user"`
	Challenge string `json:"challenge"`
	Exclude   []struct {
		ID string `json:"id"`
	} `json:"excludeCredentials"`
}

type requestOptions struct {
	RPID      string `json:"rpId"`
	Challenge string `json:"challenge"`
	Allow     []struct {
		ID string `json:"id"`
	} `json:"allowCredentials"`
}

func (a *Authenticator) flags() byte {
	f := byte(flagUP)
	if a.UV {
		f |= flagUV
	}
	if a.BE {
		f |= flagBE
	}
	if a.BS {
		f |= flagBS
	}
	return f
}

func (a *Authenticator) cose() []byte {
	point, err := a.Key.PublicKey.Bytes()
	if err != nil {
		panic(err)
	}
	out, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: point[1:33], -3: point[33:]})
	if err != nil {
		panic(err)
	}
	return out
}

func clientData(ceremony, challenge, origin string) []byte {
	out, _ := json.Marshal(map[string]any{"type": ceremony, "challenge": challenge, "origin": origin, "crossOrigin": false})
	return out
}

func (a *Authenticator) authData(rpID string, attested bool) []byte {
	hash := sha256.Sum256([]byte(rpID))
	out := append([]byte{}, hash[:]...)
	flags := a.flags()
	if attested {
		flags |= flagAT
	}
	out = append(out, flags)
	out = binary.BigEndian.AppendUint32(out, a.Counter)
	if attested {
		out = append(out, a.AAGUID[:]...)
		out = binary.BigEndian.AppendUint16(out, uint16(len(a.CredentialID)))
		out = append(out, a.CredentialID...)
		out = append(out, a.cose()...)
	}
	return out
}

func (a *Authenticator) Register(options, origin string) (string, error) {
	var o creationOptions
	if err := json.Unmarshal([]byte(options), &o); err != nil {
		return "", fmt.Errorf("parse creation options: %w", err)
	}
	return a.RegisterFor(o.RP.ID, o.User.ID, o.Challenge, origin)
}

func (a *Authenticator) RegisterFor(rpID, userID, challenge, origin string) (string, error) {
	handle, err := b64.DecodeString(userID)
	if err != nil {
		return "", fmt.Errorf("decode user ID: %w", err)
	}
	a.UserHandle = handle
	attestation, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": a.authData(rpID, true)})
	if err != nil {
		return "", err
	}
	out, err := json.Marshal(map[string]any{
		"id":    b64.EncodeToString(a.CredentialID),
		"rawId": b64.EncodeToString(a.CredentialID),
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(clientData("webauthn.create", challenge, origin)),
			"attestationObject": b64.EncodeToString(attestation),
			"transports":        a.Transports,
		},
		"clientExtensionResults":  map[string]any{},
		"authenticatorAttachment": "platform",
	})
	return string(out), err
}

func (a *Authenticator) Assert(options, origin string) (string, error) {
	var o requestOptions
	if err := json.Unmarshal([]byte(options), &o); err != nil {
		return "", fmt.Errorf("parse request options: %w", err)
	}
	if len(o.Allow) > 0 {
		allowed := false
		for _, c := range o.Allow {
			allowed = allowed || c.ID == b64.EncodeToString(a.CredentialID)
		}
		if !allowed {
			return "", errors.New("this credential is not in allowCredentials")
		}
	}
	return a.AssertFor(o.RPID, o.Challenge, origin)
}

func (a *Authenticator) AssertFor(rpID, challenge, origin string) (string, error) {
	if a.Counting {
		a.Counter++
	}
	data := a.authData(rpID, false)
	client := clientData("webauthn.get", challenge, origin)
	clientHash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), clientHash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.Key, digest[:])
	if err != nil {
		return "", err
	}
	response := map[string]any{
		"clientDataJSON":    b64.EncodeToString(client),
		"authenticatorData": b64.EncodeToString(data),
		"signature":         b64.EncodeToString(signature),
	}
	if !a.OmitHandle {
		response["userHandle"] = b64.EncodeToString(a.UserHandle)
	}
	out, err := json.Marshal(map[string]any{
		"id":                      b64.EncodeToString(a.CredentialID),
		"rawId":                   b64.EncodeToString(a.CredentialID),
		"type":                    "public-key",
		"response":                response,
		"clientExtensionResults":  map[string]any{},
		"authenticatorAttachment": "platform",
	})
	return string(out), err
}
