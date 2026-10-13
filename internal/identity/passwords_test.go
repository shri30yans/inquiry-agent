package identity

import (
	"strings"
	"testing"
)

// TestEncodeVerifyPasswordRoundTrip is the security floor of this module: a
// password that verifies must also be unrecoverable from what is stored.
func TestEncodeVerifyPasswordRoundTrip(t *testing.T) {
	const password = "correct horse battery staple"

	encoded, err := EncodePassword(password)
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	if strings.Contains(encoded, password) {
		t.Fatal("encoded hash contains the password")
	}
	if !VerifyPassword(encoded, password) {
		t.Fatal("correct password did not verify")
	}
	if VerifyPassword(encoded, password+"x") {
		t.Fatal("wrong password verified")
	}
	if VerifyPassword(encoded, "") {
		t.Fatal("empty password verified")
	}
	// Two hashes of the same password must differ, or the salt is not random and
	// two users with the same password expose each other.
	second, err := EncodePassword(password)
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	if second == encoded {
		t.Fatal("two encodings of the same password are identical: salt is not random")
	}
}

func TestEncodedPasswordFormat(t *testing.T) {
	encoded, err := EncodePassword("elevenchars!")
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	fields := strings.Split(encoded, "$")
	if len(fields) != 5 {
		t.Fatalf("want 5 fields, got %d in %q", len(fields), encoded)
	}
	if fields[0] != "argon2id" {
		t.Errorf("algorithm = %q, want argon2id", fields[0])
	}
	if fields[1] != "v=19" {
		t.Errorf("version = %q, want v=19", fields[1])
	}
	want := "m=65536,t=3,p=4"
	if fields[2] != want {
		t.Errorf("parameters = %q, want %q", fields[2], want)
	}
	// The prefix the schema documents must be byte-exact: operators grep for it.
	if prefix := "argon2id$v=19$m=65536,t=3,p=4$"; !strings.HasPrefix(encoded, prefix) {
		t.Errorf("encoding missing prefix %q", prefix)
	}
}

// TestEncodeWithSaltIsDeterministic pins the encoder against a fixed salt so the
// parser cannot quietly disagree with the writer: a hash this package writes must
// be one this package can read back forever.
func TestEncodeWithSaltIsDeterministic(t *testing.T) {
	salt := []byte("0123456789abcdef")
	encoded := encodeWithSalt(DefaultPasswordParams(), salt, "elevenchars!")

	again := encodeWithSalt(DefaultPasswordParams(), salt, "elevenchars!")
	if encoded != again {
		t.Fatal("same salt and password produced different encodings")
	}
	if !VerifyPassword(encoded, "elevenchars!") {
		t.Fatal("pinned-salt encoding did not verify")
	}
	if VerifyPassword(encoded, "elevenchars?") {
		t.Fatal("pinned-salt encoding verified a different password")
	}
	p, gotSalt, digest, err := parseEncodedPassword(encoded)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if p != DefaultPasswordParams() {
		t.Errorf("parsed params %+v, want %+v", p, DefaultPasswordParams())
	}
	if string(gotSalt) != string(salt) {
		t.Errorf("parsed salt %q, want %q", gotSalt, salt)
	}
	if len(digest) != PasswordKeyLen {
		t.Errorf("digest length %d, want %d", len(digest), PasswordKeyLen)
	}
}

func TestVerifyPasswordRejectsMalformedEncoding(t *testing.T) {
	for _, encoded := range []string{
		"",
		"not-a-hash",
		"argon2id$v=19$m=65536,t=3,p=4$AAAA",
		"bcrypt$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA", // wrong algorithm
		"argon2id$19$m=65536,t=3,p=4$c2FsdA$aGFzaA", // version without label
		"argon2id$v=19$m=abc,t=3,p=4$c2FsdA$aGFzaA", // non-numeric memory
		"argon2id$v=19$m=65536,t=3,p=4,x=1$c2FsdA",  // unknown parameter
		"argon2id$v=19$m=0,t=3,p=4$c2FsdA$aGFzaA",   // missing memory
		"argon2id$v=19$m=65536,t=3,p=4$***$aGFzaA",  // salt is not base64
		"argon2id$v=19$m=65536,t=3,p=4$$aGFzaA",     // empty salt
	} {
		if VerifyPassword(encoded, "elevenchars!") {
			t.Errorf("VerifyPassword accepted malformed encoding %q", encoded)
		}
	}
}

func TestNeedsRehash(t *testing.T) {
	encoded, err := EncodePassword("elevenchars!")
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	if NeedsRehash(encoded) {
		t.Error("a hash written with current parameters asked for a rehash")
	}
	// A hash written with weaker parameters must ask to be rewritten, or raising
	// the constants would only ever protect new accounts.
	weaker := encodeWithSalt(PasswordParams{
		Algorithm: passwordAlgorithm,
		Version:   passwordVersion,
		MemoryKiB: 1024,
		Time:      1,
		Threads:   1,
		KeyLen:    PasswordKeyLen,
	}, []byte("0123456789abcdef"), "elevenchars!")
	if !NeedsRehash(weaker) {
		t.Error("a hash with older parameters did not ask for a rehash")
	}
	// A shorter digest is a different parameter set too: verification must derive
	// to the stored length rather than the current one.
	short := encodeWithSalt(PasswordParams{
		Algorithm: passwordAlgorithm,
		Version:   passwordVersion,
		MemoryKiB: PasswordMemoryKiB,
		Time:      PasswordTime,
		Threads:   PasswordThreads,
		KeyLen:    16,
	}, []byte("0123456789abcdef"), "elevenchars!")
	if !NeedsRehash(short) {
		t.Error("a hash with a shorter key did not ask for a rehash")
	}
	if !VerifyPassword(short, "elevenchars!") {
		t.Error("a 16-byte digest did not verify against its own parameters")
	}
	for _, garbage := range []string{"", "argon2i$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA", "junk"} {
		if !NeedsRehash(garbage) {
			t.Errorf("NeedsRehash(%q) = false, want true", garbage)
		}
	}
}

func TestValidatePasswordStrength(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{"too short", "abc1234", true},
		{"minimum", strings.Repeat("a", MinPasswordLength), false},
		{"long enough", "a-very-long-passphrase-indeed", false},
		{"over the input bound", strings.Repeat("a", MaxPasswordLength+1), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePasswordStrength(tc.password)
			if got := err != nil; got != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), "password") {
				t.Fatalf("error %q should describe the password rule", err)
			}
			if err != nil && strings.Contains(err.Error(), tc.password) {
				t.Fatalf("error %q repeats the password", err)
			}
		})
	}
}

// TestNoSecretMaterialInErrorsOrParsers is the invariant that lets this file be
// read by a reviewer once instead of line-by-line forever: nothing this module
// produces can carry a password, a salt or a digest.
func TestNoSecretMaterialInErrorsOrParsers(t *testing.T) {
	const password = "sup3rs3cr3tpassw0rd"
	encoded, err := EncodePassword(password)
	if err != nil {
		t.Fatalf("EncodePassword: %v", err)
	}
	if strings.Contains(encoded, password) {
		t.Fatal("encoding contains the password")
	}

	// A malformed encoding must not echo its secret-bearing fields back. The
	// markers below are unparseable as base64, so the parser fails on the salt and
	// digest specifically: naming the defect is required, quoting the value is not.
	const saltMark = "SALT-MARKER-VALUE!!!"
	const digestMark = "DIGEST-MARKER-VALUE!!!"
	brokenEncodings := []string{
		"x",
		"a$b",
		"argon2id$v=19$m=65536,t=3,p=4$" + saltMark + "$" + digestMark,
		"weirdalgo$v=19$m=65536,t=3,p=4$" + saltMark + "$" + digestMark,
	}
	for _, broken := range brokenEncodings {
		_, _, _, err := parseEncodedPassword(broken)
		if err == nil {
			t.Fatalf("parseEncodedPassword(%q) succeeded", broken)
		}
		if strings.Contains(err.Error(), saltMark) || strings.Contains(err.Error(), digestMark) ||
			strings.Contains(err.Error(), password) {
			t.Fatalf("parse error %q leaks the input", err)
		}
	}
	if VerifyPassword("garbage", password) {
		t.Fatal("garbage verified")
	}

	// EncodePassword's only failure mode is a weak password, and its error must
	// not carry it.
	err = ValidatePasswordStrength(password[:4])
	if err == nil {
		t.Fatal("short password accepted")
	}
	if strings.Contains(err.Error(), password[:4]) {
		t.Fatalf("strength error %q leaks the password", err)
	}
}
