package identity

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Password hashing parameters, in the PHC string format the schema documents:
//
//	argon2id$v=19$m=65536,t=3,p=4$<b64 salt>$<b64 hash>
//
// The parameters are constants rather than configuration. A password hash whose
// strength depends on an environment variable is a strength that nobody can
// verify after the fact, and a mis-set value silently weakens every account
// created afterwards.
const (
	// passwordAlgorithm is argon2id: the hybrid of argon2i (side-channel
	// resistant) and argon2d (GPU-resistant). Version 19 is the current PHC
	// revision and the one x/crypto/argon2 implements.
	passwordAlgorithm = "argon2id"
	passwordVersion   = 19

	// PasswordMemoryKiB is 64 MiB per hash. The number is worth a comment
	// because it looks excessive for a login endpoint: argon2id's resistance to
	// offline cracking comes almost entirely from memory cost, and a B2B inbox
	// tool's credential store is attacker-visible by definition. 64 MiB with
	// t=3, p=4 is the OWASP-recommended floor, and costs roughly 150-250ms on
	// commodity hardware — acceptable for login, which happens a handful of
	// times per user per day.
	PasswordMemoryKiB = 64 * 1024
	// PasswordTime is the pass count. Raising time trades latency for security
	// linearly; memory is the cheaper axis, so it stays the primary defence.
	PasswordTime = 3
	// PasswordThreads is the parallelism. It is set to the lane count typical of
	// a server core pair so one login cannot occupy an entire machine.
	PasswordThreads = 4
	// PasswordKeyLen is the derived key length in bytes.
	PasswordKeyLen = 32
	// PasswordSaltLen is 16 bytes, which makes two users with the same password
	// produce unrelated hashes and defeats precomputed tables.
	PasswordSaltLen = 16

	// MinPasswordLength is the floor enforced here. Deployment configuration
	// asks for more for bootstrap accounts outside development
	// (see internal/platform/config); this is the line the application itself
	// will not cross.
	MinPasswordLength = 8
	// MaxPasswordLength bounds attacker-controlled input. argon2's cost does not
	// depend on it, but a request body should not be arbitrarily large either.
	MaxPasswordLength = 1024
)

// PasswordParams records the parameter set of one encoded hash. Verification
// uses the parameters stored with the hash, never the current constants, so
// raising them can never lock out an existing user.
type PasswordParams struct {
	Algorithm string
	Version   int
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
	KeyLen    uint32
}

// DefaultPasswordParams returns the parameters new hashes are written with.
func DefaultPasswordParams() PasswordParams {
	return PasswordParams{
		Algorithm: passwordAlgorithm,
		Version:   passwordVersion,
		MemoryKiB: PasswordMemoryKiB,
		Time:      PasswordTime,
		Threads:   PasswordThreads,
		KeyLen:    PasswordKeyLen,
	}
}

// derive runs argon2id over password+salt with these parameters.
func (p PasswordParams) derive(password string, salt []byte) []byte {
	return argon2.Key([]byte(password), salt, p.Time, p.MemoryKiB, p.Threads, p.KeyLen)
}

// EncodePassword hashes a password with the current parameters.
//
// It never includes the password, the salt or the digest in an error: an error
// string travels into logs, error trackers and sometimes a response body, and a
// hash needs only one of those to become crackable offline.
func EncodePassword(password string) (string, error) {
	if err := ValidatePasswordStrength(password); err != nil {
		return "", err
	}
	salt := make([]byte, PasswordSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("identity: password salt: %w", err)
	}
	return encodeWithSalt(DefaultPasswordParams(), salt, password), nil
}

// encodeWithSalt is split out so tests can pin a salt and assert the exact
// encoding instead of trusting a parser to agree with a writer.
func encodeWithSalt(p PasswordParams, salt []byte, password string) string {
	digest := p.derive(password, salt)
	return strings.Join([]string{
		p.Algorithm,
		fmt.Sprintf("v=%d", p.Version),
		fmt.Sprintf("m=%d,t=%d,p=%d", p.MemoryKiB, p.Time, p.Threads),
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(digest),
	}, "$")
}

// ValidatePasswordStrength applies the length floor. It deliberately does not
// check composition rules or breached-password lists: composition rules push
// users toward predictable patterns, and a breach check needs a data source this
// module does not own.
func ValidatePasswordStrength(password string) error {
	if len(password) < MinPasswordLength {
		return fmt.Errorf("identity: password shorter than %d characters: %w", MinPasswordLength, ErrWeakPassword)
	}
	if len(password) > MaxPasswordLength {
		return fmt.Errorf("identity: password longer than %d characters: %w", MaxPasswordLength, ErrWeakPassword)
	}
	return nil
}

// VerifyPassword reports whether the password matches an encoded hash.
//
// The comparison is constant-time in the digest. It cannot stop a timing attack
// on argon2 itself, but it stops the trivial "compare strings" mistake, and it
// returns a bool rather than an error precisely so that nothing here can leak
// the stored digest into a log.
func VerifyPassword(encoded, password string) bool {
	p, salt, digest, err := parseEncodedPassword(encoded)
	if err != nil {
		return false
	}
	if password == "" {
		return false
	}
	return subtle.ConstantTimeCompare(p.derive(password, salt), digest) == 1
}

// NeedsRehash reports whether an encoded hash was written with older parameters
// than the current ones.
//
// The login path calls this and rewrites the stored hash when true, which is the
// only mechanism by which parameter increases actually reach existing accounts:
// nobody re-registers to get a stronger hash.
func NeedsRehash(encoded string) bool {
	p, _, _, err := parseEncodedPassword(encoded)
	if err != nil {
		return true
	}
	return p != DefaultPasswordParams()
}

// parseEncodedPassword splits a PHC-format hash. Errors name the defect and
// never quote the value.
func parseEncodedPassword(encoded string) (PasswordParams, []byte, []byte, error) {
	fields := strings.Split(encoded, "$")
	if len(fields) != 5 {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: expected 5 dollar-separated fields")
	}
	if fields[0] != passwordAlgorithm {
		return PasswordParams{}, nil, nil, fmt.Errorf("identity: password hash: unsupported algorithm %q", fields[0])
	}

	var p PasswordParams
	p.Algorithm = fields[0]

	version, err := strconv.Atoi(strings.TrimPrefix(fields[1], "v="))
	if err != nil || version <= 0 {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: bad version field")
	}
	p.Version = version

	for _, kv := range strings.Split(fields[2], ",") {
		key, val, ok := strings.Cut(kv, "=")
		if !ok {
			return PasswordParams{}, nil, nil, errors.New("identity: password hash: bad parameter field")
		}
		n, err := strconv.ParseUint(val, 10, 32)
		if err != nil {
			return PasswordParams{}, nil, nil, errors.New("identity: password hash: bad parameter value")
		}
		switch key {
		case "m":
			p.MemoryKiB = uint32(n)
		case "t":
			p.Time = uint32(n)
		case "p":
			if n > 255 {
				return PasswordParams{}, nil, nil, errors.New("identity: password hash: parallelism out of range")
			}
			p.Threads = uint8(n)
		default:
			return PasswordParams{}, nil, nil, fmt.Errorf("identity: password hash: unknown parameter %q", key)
		}
	}
	if p.MemoryKiB == 0 || p.Time == 0 || p.Threads == 0 {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: missing parameter")
	}

	salt, err := base64.RawStdEncoding.DecodeString(fields[3])
	if err != nil {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: salt is not base64")
	}
	digest, err := base64.RawStdEncoding.DecodeString(fields[4])
	if err != nil {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: digest is not base64")
	}
	if len(salt) == 0 || len(digest) == 0 {
		return PasswordParams{}, nil, nil, errors.New("identity: password hash: empty salt or digest")
	}

	// KeyLen is not carried in the parameter field, so it is read back from the
	// decoded digest: deriving to the stored length means a truncated digest
	// fails instead of matching a prefix.
	p.KeyLen = uint32(len(digest))
	return p, salt, digest, nil
}
