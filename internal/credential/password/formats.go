package password

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/scrypt"
)

const (
	minSaltLen = 4
	minKeyLen  = 16
	maxKeyLen  = 64

	maxArgonMemoryKiB = 128 << 10
	maxArgonWorkKiB   = 256 << 10
	maxArgonTime      = 16
	maxArgonThreads   = 8

	maxScryptLogN   = 19
	maxScryptR      = 32
	maxScryptP      = 16
	maxScryptMemory = 64 << 20
	maxScryptWork   = 128 << 20

	maxBcryptCost = 12

	maxFirebaseRounds     = 8
	maxFirebaseMemoryCost = 14

	minIterations       = 1000
	maxPBKDF2SHA256Work = 2_000_000
	maxPBKDF2SHA512Work = 600_000
)

type verifier interface {
	verify(password []byte) bool
	memoryBytes() int64
}

func parse(algorithm Algorithm, encoded string) (verifier, error) {
	switch algorithm {
	case Argon2id, Argon2i:
		return parseArgon2(encoded, algorithm)
	case Bcrypt:
		return parseBcrypt(encoded)
	case Scrypt:
		return parseScrypt(encoded)
	case PBKDF2SHA256, PBKDF2SHA512:
		return parsePBKDF2(encoded, algorithm)
	case FirebaseScrypt:
		return parseFirebase(encoded)
	}
	return nil, fmt.Errorf("unknown algorithm %q", algorithm)
}

func decodeB64(s string) ([]byte, error) {
	s = strings.ReplaceAll(strings.TrimRight(s, "="), ".", "+")
	return base64.RawStdEncoding.DecodeString(s)
}

func encodeB64(b []byte) string {
	return base64.RawStdEncoding.EncodeToString(b)
}

func phcParams(field string) (map[string]string, error) {
	out := map[string]string{}
	for pair := range strings.SplitSeq(field, ",") {
		key, value, found := strings.Cut(pair, "=")
		if !found || key == "" {
			return nil, fmt.Errorf("parameter %q is not key=value", pair)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("parameter %q appears twice", key)
		}
		out[key] = value
	}
	return out, nil
}

func positive(params map[string]string, key string, maxValue int) (int, error) {
	raw, ok := params[key]
	if !ok {
		return 0, fmt.Errorf("parameter %s is missing", key)
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxValue {
		return 0, fmt.Errorf("parameter %s=%s is outside 1..%d", key, raw, maxValue)
	}
	return n, nil
}

func checkLengths(salt, key []byte) error {
	if len(salt) < minSaltLen {
		return fmt.Errorf("the salt is %d bytes; at least %d are needed", len(salt), minSaltLen)
	}
	if len(key) < minKeyLen || len(key) > maxKeyLen {
		return fmt.Errorf("the hash is %d bytes; %d to %d are accepted", len(key), minKeyLen, maxKeyLen)
	}
	return nil
}

type argonParams struct {
	variant Algorithm
	memory  uint32
	time    uint32
	threads uint8
	salt    []byte
	key     []byte
}

func (p argonParams) encode() string {
	return fmt.Sprintf("$%s$v=19$m=%d,t=%d,p=%d$%s$%s", p.variant, p.memory, p.time, p.threads, encodeB64(p.salt), encodeB64(p.key))
}

func (p argonParams) memoryBytes() int64 {
	return int64(p.memory) << 10
}

func (p argonParams) verify(password []byte) bool {
	var key []byte
	if p.variant == Argon2i {
		key = argon2.Key(password, p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
	} else {
		key = argon2.IDKey(password, p.salt, p.time, p.memory, p.threads, uint32(len(p.key)))
	}
	return equal(key, p.key)
}

func parseArgon2(encoded string, variant Algorithm) (argonParams, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 6 || fields[0] != "" || fields[1] != string(variant) {
		return argonParams{}, fmt.Errorf("not a $%s$ PHC string", variant)
	}
	if fields[2] != "v=19" {
		return argonParams{}, errors.New("only version 19 (v=19) is accepted")
	}
	params, err := phcParams(fields[3])
	if err != nil {
		return argonParams{}, err
	}
	memory, err := positive(params, "m", maxArgonMemoryKiB)
	if err != nil {
		return argonParams{}, err
	}
	t, err := positive(params, "t", maxArgonTime)
	if err != nil {
		return argonParams{}, err
	}
	threads, err := positive(params, "p", maxArgonThreads)
	if err != nil {
		return argonParams{}, err
	}
	if len(params) != 3 {
		return argonParams{}, errors.New("only the parameters m, t, and p are accepted")
	}
	if memory < 8*threads {
		return argonParams{}, errors.New("m must be at least 8 × p")
	}
	if memory*t > maxArgonWorkKiB {
		return argonParams{}, fmt.Errorf("m × t is over %d KiB", maxArgonWorkKiB)
	}
	salt, err := decodeB64(fields[4])
	if err != nil {
		return argonParams{}, fmt.Errorf("salt: %w", err)
	}
	key, err := decodeB64(fields[5])
	if err != nil {
		return argonParams{}, fmt.Errorf("hash: %w", err)
	}
	if err := checkLengths(salt, key); err != nil {
		return argonParams{}, err
	}
	return argonParams{variant: variant, memory: uint32(memory), time: uint32(t), threads: uint8(threads), salt: salt, key: key}, nil
}

var bcryptPattern = regexp.MustCompile(`^\$2[aby]\$([0-9]{2})\$[./A-Za-z0-9]{53}$`)

type bcryptHash []byte

func (h bcryptHash) memoryBytes() int64 {
	return 0
}

func (h bcryptHash) verify(password []byte) bool {
	return bcrypt.CompareHashAndPassword(h, password) == nil
}

func parseBcrypt(encoded string) (bcryptHash, error) {
	match := bcryptPattern.FindStringSubmatch(encoded)
	if match == nil {
		return nil, errors.New("not a $2a$, $2b$, or $2y$ bcrypt hash")
	}
	if cost, _ := strconv.Atoi(match[1]); cost < bcrypt.MinCost || cost > maxBcryptCost {
		return nil, fmt.Errorf("the cost %s is outside %d..%d", match[1], bcrypt.MinCost, maxBcryptCost)
	}
	return bcryptHash(encoded), nil
}

type scryptParams struct {
	logN uint
	r    int
	p    int
	salt []byte
	key  []byte
}

func (s scryptParams) encode() string {
	return fmt.Sprintf("$scrypt$ln=%d,r=%d,p=%d$%s$%s", s.logN, s.r, s.p, encodeB64(s.salt), encodeB64(s.key))
}

func (s scryptParams) memoryBytes() int64 {
	return scryptMemory(int(s.logN), s.r)
}

func (s scryptParams) verify(password []byte) bool {
	key, err := scrypt.Key(password, s.salt, 1<<s.logN, s.r, s.p, len(s.key))
	return err == nil && equal(key, s.key)
}

func scryptMemory(logN, r int) int64 {
	return 128 * int64(r) << logN
}

func checkScryptCost(logN, r, p int) error {
	memory := scryptMemory(logN, r)
	if memory > maxScryptMemory {
		return fmt.Errorf("its memory, 128 × r × 2^ln bytes, is over %d MiB", maxScryptMemory>>20)
	}
	if memory*int64(p) > maxScryptWork {
		return fmt.Errorf("its work, 128 × r × 2^ln × p bytes, is over %d MiB", maxScryptWork>>20)
	}
	return nil
}

func parseScrypt(encoded string) (scryptParams, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 5 || fields[0] != "" || fields[1] != "scrypt" {
		return scryptParams{}, errors.New("not a $scrypt$ PHC string")
	}
	params, err := phcParams(fields[2])
	if err != nil {
		return scryptParams{}, err
	}
	logN, err := positive(params, "ln", maxScryptLogN)
	if err != nil {
		return scryptParams{}, err
	}
	r, err := positive(params, "r", maxScryptR)
	if err != nil {
		return scryptParams{}, err
	}
	p, err := positive(params, "p", maxScryptP)
	if err != nil {
		return scryptParams{}, err
	}
	if len(params) != 3 {
		return scryptParams{}, errors.New("only the parameters ln, r, and p are accepted")
	}
	if err := checkScryptCost(logN, r, p); err != nil {
		return scryptParams{}, err
	}
	salt, err := decodeB64(fields[3])
	if err != nil {
		return scryptParams{}, fmt.Errorf("salt: %w", err)
	}
	key, err := decodeB64(fields[4])
	if err != nil {
		return scryptParams{}, fmt.Errorf("hash: %w", err)
	}
	if err := checkLengths(salt, key); err != nil {
		return scryptParams{}, err
	}
	return scryptParams{logN: uint(logN), r: r, p: p, salt: salt, key: key}, nil
}

type pbkdf2Params struct {
	algorithm  Algorithm
	iterations int
	salt       []byte
	key        []byte
}

func (p pbkdf2Params) digest() string {
	if p.algorithm == PBKDF2SHA512 {
		return "sha512"
	}
	return "sha256"
}

func (p pbkdf2Params) encode() string {
	return fmt.Sprintf("$pbkdf2-%s$i=%d,l=%d$%s$%s", p.digest(), p.iterations, len(p.key), encodeB64(p.salt), encodeB64(p.key))
}

func (p pbkdf2Params) memoryBytes() int64 {
	return 0
}

func (p pbkdf2Params) verify(password []byte) bool {
	h := sha256.New
	if p.algorithm == PBKDF2SHA512 {
		h = sha512.New
	}
	key, err := pbkdf2.Key(h, string(password), p.salt, p.iterations, len(p.key))
	return err == nil && equal(key, p.key)
}

func parsePBKDF2(encoded string, algorithm Algorithm) (pbkdf2Params, error) {
	p := pbkdf2Params{algorithm: algorithm}
	digest := p.digest()
	fields := strings.Split(encoded, "$")
	var rounds, salt, key string
	var saltRaw bool
	switch {
	case len(fields) == 5 && fields[0] == "" && fields[1] == "pbkdf2-"+digest:
		rounds, salt, key = fields[2], fields[3], fields[4]
		if strings.Contains(rounds, "=") {
			params, err := phcParams(rounds)
			if err != nil {
				return pbkdf2Params{}, err
			}
			raw, ok := params["i"]
			if !ok {
				return pbkdf2Params{}, errors.New("parameter i is missing")
			}
			for name := range params {
				if name != "i" && name != "l" {
					return pbkdf2Params{}, fmt.Errorf("parameter %s is not accepted", name)
				}
			}
			rounds = raw
		}
	case len(fields) == 4 && fields[0] == "pbkdf2_"+digest:
		rounds, salt, key, saltRaw = fields[1], fields[2], fields[3], true
	default:
		return pbkdf2Params{}, fmt.Errorf("not a PHC $pbkdf2-%s$ or Django pbkdf2_%s$ string", digest, digest)
	}
	iterations, err := strconv.Atoi(rounds)
	if err != nil || iterations < minIterations {
		return pbkdf2Params{}, fmt.Errorf("the iteration count %s is not a number from %d", rounds, minIterations)
	}
	p.iterations = iterations
	if saltRaw {
		p.salt = []byte(salt)
		p.key, err = base64.StdEncoding.DecodeString(key)
	} else {
		if p.salt, err = decodeB64(salt); err != nil {
			return pbkdf2Params{}, fmt.Errorf("salt: %w", err)
		}
		p.key, err = decodeB64(key)
	}
	if err != nil {
		return pbkdf2Params{}, fmt.Errorf("hash: %w", err)
	}
	if err := checkLengths(p.salt, p.key); err != nil {
		return pbkdf2Params{}, err
	}
	if limit := p.maxWork(); p.iterations > limit || p.work() > limit {
		return pbkdf2Params{}, fmt.Errorf("its work, iterations × blocks of the hash's length, is over %d", limit)
	}
	return p, nil
}

func (p pbkdf2Params) maxWork() int {
	if p.algorithm == PBKDF2SHA512 {
		return maxPBKDF2SHA512Work
	}
	return maxPBKDF2SHA256Work
}

// work counts PBKDF2's blocks: every hash-length block of the key runs every iteration.
func (p pbkdf2Params) work() int {
	size := sha256.Size
	if p.algorithm == PBKDF2SHA512 {
		size = sha512.Size
	}
	return p.iterations * ((len(p.key) + size - 1) / size)
}

type FirebaseParams struct {
	SignerKey     string
	SaltSeparator string
	Rounds        int
	MemoryCost    int
}

type firebaseHash struct {
	rounds        int
	memoryCost    int
	saltSeparator []byte
	signerKey     []byte
	salt          []byte
	hash          []byte
}

func (f firebaseHash) encode() string {
	return fmt.Sprintf("$firebase-scrypt$r=%d,m=%d$%s$%s$%s$%s", f.rounds, f.memoryCost, encodeB64(f.saltSeparator), encodeB64(f.signerKey), encodeB64(f.salt), encodeB64(f.hash))
}

func (f firebaseHash) memoryBytes() int64 {
	return scryptMemory(f.memoryCost, f.rounds)
}

func (f firebaseHash) verify(password []byte) bool {
	salted := append(f.salt[:len(f.salt):len(f.salt)], f.saltSeparator...)
	derived, err := scrypt.Key(password, salted, 1<<f.memoryCost, f.rounds, 1, 32)
	if err != nil {
		return false
	}
	block, err := aes.NewCipher(derived)
	if err != nil {
		return false
	}
	out := make([]byte, len(f.signerKey))
	cipher.NewCTR(block, make([]byte, aes.BlockSize)).XORKeyStream(out, f.signerKey)
	return equal(out, f.hash)
}

func (f firebaseHash) check() error {
	if f.rounds < 1 || f.rounds > maxFirebaseRounds {
		return fmt.Errorf("rounds %d is outside 1..%d", f.rounds, maxFirebaseRounds)
	}
	if f.memoryCost < 1 || f.memoryCost > maxFirebaseMemoryCost {
		return fmt.Errorf("memory_cost %d is outside 1..%d", f.memoryCost, maxFirebaseMemoryCost)
	}
	if len(f.signerKey) == 0 {
		return errors.New("signer_key is empty")
	}
	if len(f.salt) < minSaltLen {
		return fmt.Errorf("the salt is %d bytes; at least %d are needed", len(f.salt), minSaltLen)
	}
	if len(f.hash) != len(f.signerKey) {
		return errors.New("the hash and the signer key differ in length")
	}
	return nil
}

func parseFirebase(encoded string) (firebaseHash, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 7 || fields[0] != "" || fields[1] != "firebase-scrypt" {
		return firebaseHash{}, errors.New("not a stored Firebase scrypt hash")
	}
	params, err := phcParams(fields[2])
	if err != nil {
		return firebaseHash{}, err
	}
	var f firebaseHash
	if f.rounds, err = strconv.Atoi(params["r"]); err != nil {
		return firebaseHash{}, errors.New("parameter r is missing")
	}
	if f.memoryCost, err = strconv.Atoi(params["m"]); err != nil {
		return firebaseHash{}, errors.New("parameter m is missing")
	}
	parts := []*[]byte{&f.saltSeparator, &f.signerKey, &f.salt, &f.hash}
	for i, part := range parts {
		if *part, err = decodeB64(fields[3+i]); err != nil {
			return firebaseHash{}, err
		}
	}
	return f, f.check()
}

func decodeStd(name, s string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		if b, err = decodeB64(s); err != nil {
			return nil, fmt.Errorf("%s is not base64", name)
		}
	}
	return b, nil
}

func importFirebase(encoded string, params *FirebaseParams) (string, error) {
	if params == nil {
		return "", errors.New("FIREBASE_SCRYPT needs the project's hash parameters in `firebase`")
	}
	hashPart, saltPart, found := strings.Cut(encoded, "$")
	if !found || strings.Contains(saltPart, "$") {
		return "", errors.New("encoded is not `<base64 hash>$<base64 salt>`")
	}
	f := firebaseHash{rounds: params.Rounds, memoryCost: params.MemoryCost}
	var err error
	if f.hash, err = decodeStd("the hash", hashPart); err != nil {
		return "", err
	}
	if f.salt, err = decodeStd("the salt", saltPart); err != nil {
		return "", err
	}
	if f.signerKey, err = decodeStd("signer_key", params.SignerKey); err != nil {
		return "", err
	}
	if f.saltSeparator, err = decodeStd("salt_separator", params.SaltSeparator); err != nil {
		return "", err
	}
	if err := f.check(); err != nil {
		return "", err
	}
	return f.encode(), nil
}

func Import(algorithm Algorithm, encoded string, firebase *FirebaseParams) (Stored, error) {
	encoded = strings.TrimSpace(encoded)
	var canonical string
	var err error
	switch algorithm {
	case Argon2id, Argon2i:
		var p argonParams
		if p, err = parseArgon2(encoded, algorithm); err == nil {
			canonical = p.encode()
		}
	case Bcrypt:
		if _, err = parseBcrypt(encoded); err == nil {
			canonical = encoded
		}
	case Scrypt:
		var p scryptParams
		if p, err = parseScrypt(encoded); err == nil {
			canonical = p.encode()
		}
	case PBKDF2SHA256, PBKDF2SHA512:
		var p pbkdf2Params
		if p, err = parsePBKDF2(encoded, algorithm); err == nil {
			canonical = p.encode()
		}
	case FirebaseScrypt:
		canonical, err = importFirebase(encoded, firebase)
	default:
		err = errors.New("the algorithm is required")
	}
	if err != nil {
		return Stored{}, hashUnsupported(algorithm, err)
	}
	return Stored{Algorithm: algorithm, Encoded: canonical}, nil
}
