package password

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"golang.org/x/crypto/argon2"
)

func TestHash(t *testing.T) {
	ctx := context.Background()
	stored, err := Hash(ctx, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Algorithm != Argon2id || !strings.HasPrefix(stored.Encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("stored %+v", stored)
	}
	if !stored.Current() {
		t.Fatal("a fresh hash is not current")
	}
	tests := map[string]struct {
		password string
		want     bool
	}{
		"the same":         {"correct horse battery staple", true},
		"another":          {"correct horse battery stapler", false},
		"fullwidth (NFKC)": {"ｃｏｒｒｅｃｔ horse battery staple", true},
		"empty":            {"", false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ok, err := Verify(ctx, stored, tc.password)
			if err != nil || ok != tc.want {
				t.Fatalf("ok %v, err %v; want %v", ok, err, tc.want)
			}
		})
	}
	again, err := Hash(ctx, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if again.Encoded == stored.Encoded {
		t.Fatal("two hashes of one password share a salt")
	}
}

func TestVerifyImportAsTyped(t *testing.T) {
	ctx := context.Background()
	typed := "ｃｏｒｒｅｃｔ horse battery staple"
	salt := []byte("somesaltsomesalt")
	stored := Stored{Algorithm: Argon2id, Encoded: argonParams{
		variant: Argon2id, memory: argonMemory, time: argonTime, threads: argonThreads, salt: salt,
		key: argon2.IDKey([]byte(typed), salt, argonTime, argonMemory, argonThreads, argonKeyLen),
	}.encode()}
	tests := map[string]struct {
		password string
		want     bool
	}{
		"as typed":             {typed, true},
		"its NFKC form":        {"correct horse battery staple", false},
		"another":              {"correct horse battery stapler", false},
		"as typed, once more":  {typed, true},
		"as typed, with space": {typed + " ", false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			ok, err := Verify(ctx, stored, tc.password)
			if err != nil || ok != tc.want {
				t.Fatalf("ok %v, err %v; want %v", ok, err, tc.want)
			}
		})
	}
	if stored.Current() {
		t.Fatal("an import with the current parameters reports current, so it would never be rehashed to the NFKC form")
	}
}

func TestCurrent(t *testing.T) {
	tests := map[string]struct {
		stored Stored
		want   bool
	}{
		"weaker memory":   {Stored{Argon2id, "$argon2id$v=19$m=12288,t=3,p=1$c29tZXNhbHRzb21lc2FsdA$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", true}, false},
		"argon2i":         {Stored{Argon2i, "$argon2i$v=19$m=19456,t=2,p=1$c29tZXNhbHRzb21lc2FsdA$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", true}, false},
		"current":         {Stored{Argon2id, "$argon2id$v=19$m=19456,t=2,p=1$c29tZXNhbHRzb21lc2FsdA$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", true}, true},
		"current, import": {Stored{Argon2id, "$argon2id$v=19$m=19456,t=2,p=1$c29tZXNhbHRzb21lc2FsdA$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", false}, false},
		"short salt":      {Stored{Argon2id, "$argon2id$v=19$m=19456,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc", true}, false},
		"bcrypt":          {Stored{Bcrypt, "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", false}, false},
		"unparsable":      {Stored{Argon2id, "$argon2id$", true}, false},
		"wrong algorithm": {Stored{Argon2id, "$2a$05$CCCCCCCCCCCCCCCCCCCCC.E5YPO9kmyuRGyh0XouQYb4YMJKvyOeW", true}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tc.stored.Current(); got != tc.want {
				t.Fatalf("Current() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestVerifyDummy(t *testing.T) {
	if err := VerifyDummy(context.Background(), "anything at all"); err != nil {
		t.Fatal(err)
	}
}

func TestWeight(t *testing.T) {
	share := int64(memoryBudget / runtime.GOMAXPROCS(0))
	tests := map[string]struct {
		memory int64
		want   int64
	}{
		"no memory takes a CPU's share": {0, share},
		"the default hash":              {argonMemory << 10, max(argonMemory<<10, share)},
		"the largest import":            {maxArgonMemoryKiB << 10, max(maxArgonMemoryKiB<<10, share)},
		"past the budget":               {2 * memoryBudget, memoryBudget},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := weight(tc.memory); got != tc.want {
				t.Fatalf("weight(%d) = %d, want %d", tc.memory, got, tc.want)
			}
		})
	}
}

func TestBusy(t *testing.T) {
	if err := hashing.Acquire(context.Background(), memoryBudget); err != nil {
		t.Fatal(err)
	}
	defer hashing.Release(memoryBudget)
	_, err := Hash(context.Background(), "correct horse battery staple")
	if connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("a full semaphore answered %v, want UNAVAILABLE", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Hash(ctx, "correct horse battery staple"); !errors.Is(err, context.Canceled) {
		t.Fatalf("a cancelled wait answered %v", err)
	}
}
