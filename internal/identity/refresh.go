package identity

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"uuid"
)

const (
	refreshPrefix   = "ea_rt_"
	linkPrefix      = "ea_lt_"
	refreshSeedSize = 32
)

func refreshMAC(seed []byte, counter uint32) []byte {
	h := hmac.New(sha256.New, seed)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], counter)
	h.Write(n[:])
	return h.Sum(nil)
}

func encodeRefreshToken(sessionID uuid.UUID, seed []byte, counter uint32) string {
	raw := make([]byte, 0, 16+4+sha256.Size)
	raw = append(raw, sessionID[:]...)
	raw = binary.BigEndian.AppendUint32(raw, counter)
	raw = append(raw, refreshMAC(seed, counter)...)
	return refreshPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

func decodeRefreshToken(token string) (sessionID uuid.UUID, counter uint32, mac []byte, ok bool) {
	body, found := strings.CutPrefix(token, refreshPrefix)
	if !found {
		return uuid.UUID{}, 0, nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || len(raw) != 16+4+sha256.Size {
		return uuid.UUID{}, 0, nil, false
	}
	return uuid.UUID(raw[:16]), binary.BigEndian.Uint32(raw[16:20]), raw[20:], true
}
