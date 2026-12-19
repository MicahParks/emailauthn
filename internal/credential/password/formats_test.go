package password

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	emailauthnv1 "github.com/MicahParks/emailauthn/gen/emailauthn/v1"
	"github.com/MicahParks/emailauthn/internal/apierr"
)

func phc(t *testing.T, format, saltText, keyHex string) string {
	t.Helper()
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer("{salt}", encodeB64([]byte(saltText)), "{key}", encodeB64(key)).Replace(format)
}

const (
	rfc7914PBKDF2 = "4ddcd8f60b98be21830cee5ef22701f9641a4418d04c0414aeff08876b34ab56a1d425a1225833549adb841b51c9b3176a272bdebba1d078478f62b397f33c8d"
	rfc7914Scrypt = "fdbabe1c9d3472007856e7190d01e9fe7c6ad7cbc8237830e77376634b3731622eaf30d92e22a3886ff109279d9830dac727afb94a83ee6d8360cbdfa2cc0640"
	firebaseKey   = "jxspr8Ki0RYycVU8zykbdLGjFQ3McFUH0uiiTvC8pVMXAn210wjLNmdZJzxUECKbm0QsEmYUSDzZvpjeJ9WmXA=="
)

var firebaseParams = &FirebaseParams{SignerKey: firebaseKey, SaltSeparator: "Bw==", Rounds: 8, MemoryCost: 14}

func TestImportVectors(t *testing.T) {
	tests := map[string]struct {
		algorithm Algorithm
		encoded   string
		firebase  *FirebaseParams
		password  string
	}{
		"argon2id reference": {
			algorithm: Argon2id,
			encoded:   "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc",
			password:  "password",
		},
		"argon2i reference": {
			algorithm: Argon2i,
			encoded:   "$argon2i$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$wWKIMhR9lyDFvRz9YTZweHKfbftvj+qf+YFY4NeBbtA",
			password:  "password",
		},
		"bcrypt 2a openwall": {
			algorithm: Bcrypt,
			encoded:   "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW",
			password:  "U*U",
		},
		"bcrypt 2a openwall second": {
			algorithm: Bcrypt,
			encoded:   "$2a$05$CCCCCCCCCCCCCCCCCCCCC.VGOzA784oUp/Z0DY336zx7pLYAy0lwK",
			password:  "U*U*",
		},
		"bcrypt 2a openwall third": {
			algorithm: Bcrypt,
			encoded:   "$2a$05$XXXXXXXXXXXXXXXXXXXXXOAcXxm9kjPGEMsLznoKqmqw7tc8WCx4a",
			password:  "U*U*U",
		},
		"bcrypt past 72 bytes": {
			algorithm: Bcrypt,
			encoded:   "$2a$05$abcdefghijklmnopqrstuu5s2v8.iXieOjg/.AySBTTZIIVFJeBui",
			password:  "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789chars after 72 are ignored",
		},
		"bcrypt 2y": {
			algorithm: Bcrypt,
			encoded:   "$2y$05$/OK.fbVrR/bpIqNJ5ianF.Sa7shbm4.OzKpvFnX1pQLmQW96oUlCq",
			password:  "\xa3",
		},
		"scrypt rfc 7914": {
			algorithm: Scrypt,
			encoded:   phc(t, "$scrypt$ln=10,r=8,p=16${salt}${key}", "NaCl", rfc7914Scrypt),
			password:  "password",
		},
		"scrypt passlib": {
			algorithm: Scrypt,
			encoded:   "$scrypt$ln=16,r=8,p=1$aM15713r3Xsvxbi31lqr1Q$nFNh2CVHVjNldFVKDHDlm4CbdRSCdEBsjjJxD+iCs5E",
			password:  "password",
		},
		"pbkdf2-sha256 rfc 7914 phc": {
			algorithm: PBKDF2SHA256,
			encoded:   phc(t, "$pbkdf2-sha256$i=80000,l=64${salt}${key}", "NaCl", rfc7914PBKDF2),
			password:  "Password",
		},
		"pbkdf2-sha256 passlib": {
			algorithm: PBKDF2SHA256,
			encoded:   "$pbkdf2-sha256$6400$0ZrzXitFSGltTQnBWOsdAw$Y11AchqV4b0sUisdZd0Xr97KWoymNE0LNNrnEgY4H9M",
			password:  "password",
		},
		"pbkdf2-sha512 passlib": {
			algorithm: PBKDF2SHA512,
			encoded:   "$pbkdf2-sha512$25000$TmFDbC1zYWx0LTUxMg$CN7iwu5EUXKQ9fnQllp8/6CAmJn.kN.iZ0nZD64ikYSjr054LRUhkbtp8lZuBEkghqWh/LUjM3afwro53R7MDg",
			password:  "password",
		},
		"pbkdf2-sha256 django": {
			algorithm: PBKDF2SHA256,
			encoded:   "pbkdf2_sha256$870000$seasalt$wJSpLMQRQz0Dhj/pFpbyjMj71B2gUYp6HJS5AU+32Ac=",
			password:  "lètmein",
		},
		"firebase scrypt": {
			algorithm: FirebaseScrypt,
			encoded:   "lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ==$42xEC+ixf3L2lw==",
			firebase:  firebaseParams,
			password:  "user1password",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			stored, err := Import(tc.algorithm, tc.encoded, tc.firebase)
			if err != nil {
				t.Fatalf("import: %v", err)
			}
			if stored.Algorithm != tc.algorithm {
				t.Fatalf("algorithm %s, want %s", stored.Algorithm, tc.algorithm)
			}
			ok, err := Verify(ctx, stored, tc.password)
			if err != nil || !ok {
				t.Fatalf("the right password: ok %v, err %v", ok, err)
			}
			ok, err = Verify(ctx, stored, "x"+tc.password)
			if err != nil || ok {
				t.Fatalf("a wrong password: ok %v, err %v", ok, err)
			}
			if stored.Current() {
				t.Fatal("an imported hash reports current parameters")
			}
			again, err := Import(tc.algorithm, stored.Encoded, tc.firebase)
			if tc.algorithm != FirebaseScrypt && (err != nil || again != stored) {
				t.Fatalf("the canonical form does not import to itself: %v, %+v", err, again)
			}
		})
	}
}

func TestImportRefused(t *testing.T) {
	salt := encodeB64([]byte("somesalt"))
	key := encodeB64(make([]byte, 32))
	tests := map[string]struct {
		algorithm Algorithm
		encoded   string
		firebase  *FirebaseParams
	}{
		"bare md5":               {Bcrypt, "5f4dcc3b5aa765d61d8327deb882cf99", nil},
		"bare sha-256 as pbkdf2": {PBKDF2SHA256, "5e884898da28047151d0e56f8dc6292773603d0d6aabbdd62a11ef721d1542d8", nil},
		"des crypt":              {Bcrypt, "abJnggxhB/yWI", nil},
		"md5 crypt":              {Bcrypt, "$1$saltsalt$qjXMvbEw8oaL.CzflDugX/", nil},
		"bcrypt 2x":              {Bcrypt, "$2x$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", nil},
		"bcrypt cost 3":          {Bcrypt, "$2a$03$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", nil},
		"bcrypt cost 32":         {Bcrypt, "$2a$32$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", nil},
		"bcrypt truncated":       {Bcrypt, "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvy", nil},
		"argon2 version 16":      {Argon2id, "$argon2id$v=16$m=65536,t=2,p=1$" + salt + "$" + key, nil},
		"argon2 no version":      {Argon2id, "$argon2id$m=65536,t=2,p=1$" + salt + "$" + key, nil},
		"argon2 t over bound":    {Argon2id, "$argon2id$v=19$m=65536,t=17,p=1$" + salt + "$" + key, nil},
		"argon2 unsalted":        {Argon2id, "$argon2id$v=19$m=65536,t=2,p=1$$" + key, nil},
		"argon2 short key":       {Argon2id, "$argon2id$v=19$m=65536,t=2,p=1$" + salt + "$" + encodeB64(make([]byte, 8)), nil},
		"argon2 extra parameter": {Argon2id, "$argon2id$v=19$m=65536,t=2,p=1,data=eA$" + salt + "$" + key, nil},
		"argon2i as argon2id":    {Argon2id, "$argon2i$v=19$m=65536,t=2,p=1$" + salt + "$" + key, nil},
		"scrypt N over 2^20":     {Scrypt, "$scrypt$ln=21,r=8,p=1$" + salt + "$" + key, nil},
		"scrypt unsalted":        {Scrypt, "$scrypt$ln=16,r=8,p=1$$" + key, nil},
		"pbkdf2 999 iterations":  {PBKDF2SHA256, "$pbkdf2-sha256$i=999$" + salt + "$" + key, nil},
		"pbkdf2 digest mismatch": {PBKDF2SHA512, "$pbkdf2-sha256$i=1000$" + salt + "$" + key, nil},
		"pbkdf2 sha1":            {PBKDF2SHA256, "$pbkdf2$1000$" + salt + "$" + key, nil},
		"django unsalted":        {PBKDF2SHA256, "pbkdf2_sha256$1000$$" + base64.StdEncoding.EncodeToString(make([]byte, 32)), nil},
		"firebase no parameters": {FirebaseScrypt, "lSrfV15cpx95$42xEC+ixf3L2lw==", nil},
		"firebase no salt":       {FirebaseScrypt, "lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ==", firebaseParams},
		"no algorithm":           {"", "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", nil},
		"empty":                  {Bcrypt, "", nil},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Import(tc.algorithm, tc.encoded, tc.firebase)
			if got := apierr.ReasonOf(err); got != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_HASH_UNSUPPORTED {
				t.Fatalf("reason %v (%v), want PASSWORD_HASH_UNSUPPORTED", got, err)
			}
		})
	}
}

func TestImportBounds(t *testing.T) {
	salt := encodeB64([]byte("somesaltsomesalt"))
	key32 := encodeB64(make([]byte, 32))
	key64 := encodeB64(make([]byte, 64))
	argon := func(variant string, m, t, p int) string {
		return fmt.Sprintf("$%s$v=19$m=%d,t=%d,p=%d$%s$%s", variant, m, t, p, salt, key32)
	}
	bcryptCost := func(cost string) string {
		return "$2b$" + cost + "$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW"
	}
	scrypt := func(ln, r, p int) string {
		return fmt.Sprintf("$scrypt$ln=%d,r=%d,p=%d$%s$%s", ln, r, p, salt, key32)
	}
	pbkdf2 := func(digest string, i int, key string) string {
		return fmt.Sprintf("$pbkdf2-%s$i=%d$%s$%s", digest, i, salt, key)
	}
	firebase := func(rounds, memoryCost int) *FirebaseParams {
		return &FirebaseParams{SignerKey: firebaseKey, SaltSeparator: "Bw==", Rounds: rounds, MemoryCost: memoryCost}
	}
	firebaseEncoded := "lSrfV15cpx95/sZS2W9c9Kp6i/LVgQNDNC/qzrCnh1SAyZvqmZqAjTdn3aoItz+VHjoZilo78198JAdRuid5lQ==$42xEC+ixf3L2lw=="
	tests := map[string]struct {
		algorithm Algorithm
		encoded   string
		firebase  *FirebaseParams
		ok        bool
	}{
		"argon2id at 128 MiB, t=2":          {Argon2id, argon("argon2id", 131072, 2, 1), nil, true},
		"argon2id Django, 100 MiB, p=8":     {Argon2id, argon("argon2id", 102400, 2, 8), nil, true},
		"argon2id PHP, 64 MiB, t=4":         {Argon2id, argon("argon2id", 65536, 4, 1), nil, true},
		"argon2id t=16 at 16 MiB":           {Argon2id, argon("argon2id", 16384, 16, 1), nil, true},
		"argon2id past 128 MiB":             {Argon2id, argon("argon2id", 131073, 1, 1), nil, false},
		"argon2id m × t past 256 MiB":       {Argon2id, argon("argon2id", 65537, 4, 1), nil, false},
		"argon2id t=17":                     {Argon2id, argon("argon2id", 8192, 17, 1), nil, false},
		"argon2id p=9":                      {Argon2id, argon("argon2id", 65536, 2, 9), nil, false},
		"argon2i at 128 MiB, t=2":           {Argon2i, argon("argon2i", 131072, 2, 1), nil, true},
		"argon2i m × t past 256 MiB":        {Argon2i, argon("argon2i", 131072, 3, 1), nil, false},
		"bcrypt cost 4":                     {Bcrypt, bcryptCost("04"), nil, true},
		"bcrypt cost 12":                    {Bcrypt, bcryptCost("12"), nil, true},
		"bcrypt cost 3":                     {Bcrypt, bcryptCost("03"), nil, false},
		"bcrypt cost 13":                    {Bcrypt, bcryptCost("13"), nil, false},
		"bcrypt cost 31":                    {Bcrypt, bcryptCost("31"), nil, false},
		"scrypt passlib, 64 MiB":            {Scrypt, scrypt(16, 8, 1), nil, true},
		"scrypt 64 MiB, p=2":                {Scrypt, scrypt(16, 8, 2), nil, true},
		"scrypt 16 MiB, p=8":                {Scrypt, scrypt(14, 8, 8), nil, true},
		"scrypt past 64 MiB":                {Scrypt, scrypt(17, 8, 1), nil, false},
		"scrypt r=32 past 64 MiB":           {Scrypt, scrypt(15, 32, 1), nil, false},
		"scrypt work past 128 MiB":          {Scrypt, scrypt(16, 8, 3), nil, false},
		"scrypt p=17":                       {Scrypt, scrypt(4, 8, 17), nil, false},
		"pbkdf2-sha256 2M, 32 bytes":        {PBKDF2SHA256, pbkdf2("sha256", 2_000_000, key32), nil, true},
		"pbkdf2-sha256 Django 1.8M":         {PBKDF2SHA256, "pbkdf2_sha256$1800000$seasalt$" + base64.StdEncoding.EncodeToString(make([]byte, 32)), nil, true},
		"pbkdf2-sha256 1M, 64 bytes":        {PBKDF2SHA256, pbkdf2("sha256", 1_000_000, key64), nil, true},
		"pbkdf2-sha256 past 2M":             {PBKDF2SHA256, pbkdf2("sha256", 2_000_001, key32), nil, false},
		"pbkdf2-sha256 past 1M, 64 bytes":   {PBKDF2SHA256, pbkdf2("sha256", 1_000_001, key64), nil, false},
		"pbkdf2-sha256 overflowing":         {PBKDF2SHA256, pbkdf2("sha256", 1<<62, key64), nil, false},
		"pbkdf2-sha512 600k":                {PBKDF2SHA512, pbkdf2("sha512", 600_000, key64), nil, true},
		"pbkdf2-sha512 past 600k":           {PBKDF2SHA512, pbkdf2("sha512", 600_001, key64), nil, false},
		"firebase rounds 8, memory cost 14": {FirebaseScrypt, firebaseEncoded, firebase(8, 14), true},
		"firebase rounds 9":                 {FirebaseScrypt, firebaseEncoded, firebase(9, 14), false},
		"firebase memory cost 15":           {FirebaseScrypt, firebaseEncoded, firebase(8, 15), false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Import(tc.algorithm, tc.encoded, tc.firebase)
			if tc.ok && err != nil {
				t.Fatalf("refused: %v", err)
			}
			if !tc.ok && apierr.ReasonOf(err) != emailauthnv1.ErrorReason_ERROR_REASON_PASSWORD_HASH_UNSUPPORTED {
				t.Fatalf("reason %v (%v), want PASSWORD_HASH_UNSUPPORTED", apierr.ReasonOf(err), err)
			}
		})
	}
}

// BenchmarkVerifyCeiling verifies a wrong password against the slowest parameters each format accepts. Run it
// on one core: go test -run '^$' -bench VerifyCeiling -benchtime 5x -cpu 1 ./internal/credential/password/
func BenchmarkVerifyCeiling(b *testing.B) {
	salt := []byte("somesaltsomesalt")
	key32, key64 := make([]byte, 32), make([]byte, 64)
	bcryptEncoded, err := bcrypt.GenerateFromPassword([]byte("password"), maxBcryptCost)
	if err != nil {
		b.Fatal(err)
	}
	ceilings := map[string]verifier{
		"argon2id m=128MiB t=2 p=1":     argonParams{variant: Argon2id, memory: maxArgonMemoryKiB, time: 2, threads: 1, salt: salt, key: key32},
		"argon2id m=128MiB t=2 p=8":     argonParams{variant: Argon2id, memory: maxArgonMemoryKiB, time: 2, threads: maxArgonThreads, salt: salt, key: key32},
		"argon2id m=16MiB t=16 p=1":     argonParams{variant: Argon2id, memory: maxArgonWorkKiB / maxArgonTime, time: maxArgonTime, threads: 1, salt: salt, key: key32},
		"argon2i m=128MiB t=2 p=1":      argonParams{variant: Argon2i, memory: maxArgonMemoryKiB, time: 2, threads: 1, salt: salt, key: key32},
		"bcrypt cost=12":                bcryptHash(bcryptEncoded),
		"scrypt ln=16 r=8 p=2":          scryptParams{logN: 16, r: 8, p: 2, salt: salt, key: key32},
		"scrypt ln=14 r=32 p=2":         scryptParams{logN: 14, r: 32, p: 2, salt: salt, key: key32},
		"pbkdf2-sha256 i=2M l=32":       pbkdf2Params{algorithm: PBKDF2SHA256, iterations: maxPBKDF2SHA256Work, salt: salt, key: key32},
		"pbkdf2-sha256 i=1M l=64":       pbkdf2Params{algorithm: PBKDF2SHA256, iterations: maxPBKDF2SHA256Work / 2, salt: salt, key: key64},
		"pbkdf2-sha512 i=600k l=64":     pbkdf2Params{algorithm: PBKDF2SHA512, iterations: maxPBKDF2SHA512Work, salt: salt, key: key64},
		"firebase_scrypt rounds=8 m=14": firebaseHash{rounds: maxFirebaseRounds, memoryCost: maxFirebaseMemoryCost, saltSeparator: []byte{7}, signerKey: key64, salt: salt, hash: key64},
	}
	for name, v := range ceilings {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if v.verify([]byte("ｗｒｏｎｇ password")) {
					b.Fatal("a wrong password verified")
				}
			}
		})
	}
}
