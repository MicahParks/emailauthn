package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"slices"
)

var ErrUnknownKey = errors.New("sealed with an encryption key this instance does not hold")

type Key struct {
	ID    string
	Bytes []byte
}

type Keyring struct {
	current Key
	byID    map[string]Key
	ids     []string
}

func NewKeyring(keys []Key) (*Keyring, error) {
	if len(keys) == 0 {
		return nil, errors.New("no encryption keys")
	}
	byID := make(map[string]Key, len(keys))
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		if k.ID == "" || len(k.ID) > 255 {
			return nil, fmt.Errorf("encryption key ID %q must be 1 to 255 bytes", k.ID)
		}
		if len(k.Bytes) != 32 {
			return nil, fmt.Errorf("encryption key %q must be 32 bytes", k.ID)
		}
		if _, ok := byID[k.ID]; ok {
			return nil, fmt.Errorf("encryption key ID %q is listed twice", k.ID)
		}
		byID[k.ID] = k
		ids = append(ids, k.ID)
	}
	return &Keyring{current: keys[0], byID: byID, ids: ids}, nil
}

func KeyID(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:4])
}

func (r *Keyring) CurrentID() string {
	return r.current.ID
}

func (r *Keyring) IDs() []string {
	return slices.Clone(r.ids)
}

func (r *Keyring) Holds(id string) bool {
	_, ok := r.byID[id]
	return ok
}

func (r *Keyring) Seal(purpose string, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(r.current.Bytes)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("read nonce: %w", err)
	}
	out := make([]byte, 0, 1+len(r.current.ID)+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, byte(len(r.current.ID)))
	out = append(out, r.current.ID...)
	out = append(out, nonce...)
	return gcm.Seal(out, nonce, plaintext, []byte(purpose)), nil
}

func (r *Keyring) Open(purpose string, sealed []byte) ([]byte, error) {
	key, rest, err := r.split(sealed)
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(key.Bytes)
	if err != nil {
		return nil, err
	}
	if len(rest) < gcm.NonceSize() {
		return nil, errors.New("sealed value is truncated")
	}
	plaintext, err := gcm.Open(nil, rest[:gcm.NonceSize()], rest[gcm.NonceSize():], []byte(purpose))
	if err != nil {
		return nil, fmt.Errorf("open sealed %s: %w", purpose, err)
	}
	return plaintext, nil
}

func (r *Keyring) MAC(purpose string, parts ...[]byte) []byte {
	out := make([]byte, 0, 1+len(r.current.ID)+sha256.Size)
	out = append(out, byte(len(r.current.ID)))
	out = append(out, r.current.ID...)
	return append(out, mac(r.current.Bytes, purpose, parts)...)
}

func (r *Keyring) VerifyMAC(purpose string, tagged []byte, parts ...[]byte) bool {
	key, tag, err := r.split(tagged)
	if err != nil {
		return false
	}
	return hmac.Equal(tag, mac(key.Bytes, purpose, parts))
}

func (r *Keyring) split(b []byte) (Key, []byte, error) {
	if len(b) < 1 || len(b) < 1+int(b[0]) {
		return Key{}, nil, errors.New("sealed value is truncated")
	}
	key, ok := r.byID[string(b[1:1+int(b[0])])]
	if !ok {
		return Key{}, nil, ErrUnknownKey
	}
	return key, b[1+int(b[0]):], nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("build cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("build GCM: %w", err)
	}
	return gcm, nil
}

func mac(key []byte, purpose string, parts [][]byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(purpose))
	for _, p := range parts {
		h.Write([]byte{0})
		h.Write(p)
	}
	return h.Sum(nil)
}

func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func Bytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Errorf("read random bytes: %w", err))
	}
	return b
}

func Token(n int) string {
	return base64.RawURLEncoding.EncodeToString(Bytes(n))
}

func Digits(n int) string {
	ten := big.NewInt(10)
	out := make([]byte, n)
	for i := range out {
		d, err := rand.Int(rand.Reader, ten)
		if err != nil {
			panic(fmt.Errorf("read random digit: %w", err))
		}
		out[i] = byte('0' + d.Int64())
	}
	return string(out)
}
