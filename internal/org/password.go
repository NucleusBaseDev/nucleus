package org

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// argon2id parameters (OWASP minimum): m = 19 MiB, t = 2, p = 1, 16-byte
// salt, 32-byte key, stored as a PHC string.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32
)

var b64 = base64.RawStdEncoding

// HashPassword returns the argon2id PHC string for password.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

var errBadHash = errors.New("org: not an argon2id PHC string")

// VerifyPassword reports whether password matches the PHC string, comparing
// in constant time. It always runs one full argon2id derivation, using the
// parameters stored in the hash.
func VerifyPassword(password, phc string) bool {
	ok, err := verify(password, phc)
	return err == nil && ok
}

func verify(password, phc string) (bool, error) {
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errBadHash
	}
	var v int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &v); err != nil || v != argon2.Version {
		return false, errBadHash
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil || m == 0 || t == 0 || p == 0 {
		return false, errBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

var (
	dummyOnce sync.Once
	dummy     string
)

// dummyHash is verified against when the username is unknown or has no
// password, so every sign-in costs one argon2id derivation.
func dummyHash() string {
	dummyOnce.Do(func() {
		h, err := HashPassword("nucleus-timing-equalizer")
		if err != nil {
			panic(err)
		}
		dummy = h
	})
	return dummy
}

// passwordProblem returns the validation reason for a password, or "".
func passwordProblem(p string) string {
	n := utf8.RuneCountInString(p)
	switch {
	case n < MinPasswordLen:
		return "password_short"
	case n > maxPasswordLen:
		return "password_long"
	}
	return ""
}

// ValidPassword reports whether p meets the password rules (at least 12
// characters).
func ValidPassword(p string) bool { return passwordProblem(p) == "" }

// secretDigest is what the idempotency payload hash sees instead of a
// password or token: its SHA-256 (AD-13 hash, never the secret itself).
func secretDigest(s string) string {
	if s == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// validSessionHash reports whether s is a lowercase hex SHA-256.
func validSessionHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
