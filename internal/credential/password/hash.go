package password

import (
	"context"
	"crypto/subtle"
	"fmt"
	"runtime"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"golang.org/x/crypto/argon2"
	"golang.org/x/sync/semaphore"

	"github.com/MicahParks/emailauthn/internal/postgres"
	"github.com/MicahParks/emailauthn/internal/secret"
)

type Algorithm string

const (
	Argon2id       Algorithm = "argon2id"
	Argon2i        Algorithm = "argon2i"
	Bcrypt         Algorithm = "bcrypt"
	Scrypt         Algorithm = "scrypt"
	PBKDF2SHA256   Algorithm = "pbkdf2_sha256"
	PBKDF2SHA512   Algorithm = "pbkdf2_sha512"
	FirebaseScrypt Algorithm = "firebase_scrypt"
)

const (
	argonMemory  = 19 * 1024
	argonTime    = 2
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16

	slotWait     = 2 * time.Second
	memoryBudget = 256 << 20
)

type Stored struct {
	Algorithm  Algorithm
	Encoded    string
	Normalized bool
}

var hashing = semaphore.NewWeighted(memoryBudget)

var errBusy = connect.NewError(connect.CodeUnavailable, "too many passwords are being checked at once; try again in a moment")

// weight is a hash's memory, and at least a CPU's share of the budget, so at most GOMAXPROCS hashes run at
// once and together they never hold more than memoryBudget.
func weight(memory int64) int64 {
	return min(max(memory, memoryBudget/int64(runtime.GOMAXPROCS(0))), memoryBudget)
}

func acquire(ctx context.Context, memory int64) (func(), error) {
	postgres.AssertNoTransaction("hash a password")
	n := weight(memory)
	wait, cancel := context.WithTimeout(ctx, slotWait)
	defer cancel()
	if err := hashing.Acquire(wait, n); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errBusy
	}
	return func() { hashing.Release(n) }, nil
}

func Hash(ctx context.Context, password string) (Stored, error) {
	release, err := acquire(ctx, argonMemory*1024)
	if err != nil {
		return Stored{}, err
	}
	defer release()
	salt := secret.Bytes(argonSaltLen)
	key := argon2.IDKey([]byte(Normalize(password)), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	encoded := argonParams{variant: Argon2id, memory: argonMemory, time: argonTime, threads: argonThreads, salt: salt, key: key}.encode()
	return Stored{Algorithm: Argon2id, Encoded: encoded, Normalized: true}, nil
}

func (s Stored) Current() bool {
	if s.Algorithm != Argon2id || !s.Normalized {
		return false
	}
	p, err := parseArgon2(s.Encoded, Argon2id)
	if err != nil {
		return false
	}
	return p.memory == argonMemory && p.time == argonTime && p.threads == argonThreads && len(p.key) == argonKeyLen && len(p.salt) >= argonSaltLen
}

func Verify(ctx context.Context, s Stored, password string) (bool, error) {
	v, err := parse(s.Algorithm, s.Encoded)
	if err != nil {
		return false, fmt.Errorf("parse stored %s hash: %w", s.Algorithm, err)
	}
	release, err := acquire(ctx, v.memoryBytes())
	if err != nil {
		return false, err
	}
	defer release()
	if s.Normalized {
		password = Normalize(password)
	}
	return v.verify([]byte(password)), nil
}

var dummy = sync.OnceValue(func() Stored {
	salt := secret.Bytes(argonSaltLen)
	key := argon2.IDKey(secret.Bytes(argonKeyLen), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return Stored{Algorithm: Argon2id, Encoded: argonParams{variant: Argon2id, memory: argonMemory, time: argonTime, threads: argonThreads, salt: salt, key: key}.encode(), Normalized: true}
})

func VerifyDummy(ctx context.Context, password string) error {
	_, err := Verify(ctx, dummy(), password)
	return err
}

func equal(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}
