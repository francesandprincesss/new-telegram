package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const (
	minPasswordCharacters  = 8
	maxPasswordCharacters  = 72
	legacyMinPasswordBytes = 8
	legacyMaxPasswordBytes = 72

	argonMemory      = 19 * 1024
	argonIterations  = 2
	argonParallelism = 1
	saltLength       = 16
	keyLength        = 32
)

var argonPrefix = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$", argon2.Version, argonMemory, argonIterations, argonParallelism)

type passwordHasher struct{}

func NewPasswordHasher() PasswordHasher { return passwordHasher{} }

func validatePassword(password string) error {
	if !utf8.ValidString(password) {
		return fmt.Errorf("password must be valid UTF-8")
	}
	size := utf8.RuneCountInString(password)
	if size < minPasswordCharacters {
		return fmt.Errorf("password must contain at least %d characters", minPasswordCharacters)
	}
	if size > maxPasswordCharacters {
		return fmt.Errorf("password must contain at most %d characters", maxPasswordCharacters)
	}
	return nil
}

func (passwordHasher) Hash(password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	var salt [saltLength]byte
	if _, err := rand.Read(salt[:]); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt[:], argonIterations, argonMemory, argonParallelism, keyLength)
	return argonPrefix + base64.RawStdEncoding.EncodeToString(salt[:]) + "$" + base64.RawStdEncoding.EncodeToString(hash), nil
}

func (passwordHasher) Compare(hash, password string) error {
	if strings.HasPrefix(hash, "$2a$") {
		// Old accounts used the same lower bound measured in UTF-8 bytes.
		if len(password) < legacyMinPasswordBytes || len(password) > legacyMaxPasswordBytes {
			_ = bcrypt.CompareHashAndPassword([]byte(hash), []byte("invalid-password-placeholder"))
			return bcrypt.ErrMismatchedHashAndPassword
		}
		return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	}

	// Verify only the known Argon2id profile. Never allocate from parameters in a stored hash.
	encoded, ok := strings.CutPrefix(hash, argonPrefix)
	if !ok {
		return fmt.Errorf("unsupported password hash")
	}
	saltText, keyText, _ := strings.Cut(encoded, "$")
	salt, saltErr := base64.RawStdEncoding.DecodeString(saltText)
	key, keyErr := base64.RawStdEncoding.DecodeString(keyText)
	if saltErr != nil || keyErr != nil || len(salt) != saltLength || len(key) != keyLength {
		return fmt.Errorf("invalid Argon2id hash")
	}
	candidate := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, keyLength)
	if subtle.ConstantTimeCompare(candidate, key) != 1 {
		return bcrypt.ErrMismatchedHashAndPassword
	}
	return nil
}
