package field

import (
	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/credential/password"
	"github.com/MicahParks/emailauthn/internal/wire"
)

func PasswordHash(h *emailauthnv1.PasswordHash) (password.Stored, error) {
	var firebase *password.FirebaseParams
	if h.HasFirebase() {
		f := h.GetFirebase()
		firebase = &password.FirebaseParams{
			SignerKey:     f.GetSignerKey(),
			SaltSeparator: f.GetSaltSeparator(),
			Rounds:        int(f.GetRounds()),
			MemoryCost:    int(f.GetMemoryCost()),
		}
	}
	return password.Import(password.Algorithm(wire.EnumText(h.GetAlgorithm())), h.GetEncoded(), firebase)
}
