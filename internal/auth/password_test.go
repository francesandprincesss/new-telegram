package auth

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestPasswordHasher(t *testing.T) {
	hasher := NewPasswordHasher()
	password := strings.Repeat("🙂", 72)
	hash, err := hasher.Hash(password)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatal("Hash() did not return an Argon2id hash")
	}
	if err := hasher.Compare(hash, password); err != nil {
		t.Fatalf("Compare() error = %v", err)
	}
	if err := hasher.Compare(hash, strings.Repeat("🙂", 71)+"😃"); err == nil {
		t.Fatal("Compare() accepted a wrong password")
	}
}

func TestPasswordHasherRejectsInvalidLengths(t *testing.T) {
	hasher := NewPasswordHasher()
	for _, password := range []string{strings.Repeat("я", 7), strings.Repeat("🙂", 73)} {
		if _, err := hasher.Hash(password); err == nil {
			t.Fatal("Hash() accepted an invalid password length")
		}
	}
}

func TestPasswordHasherComparesLegacyBcrypt(t *testing.T) {
	hasher := NewPasswordHasher()
	password := "парó"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := hasher.Compare(string(hash), password); err != nil {
		t.Fatalf("Compare() rejected a legacy password: %v", err)
	}
	maxLegacy := strings.Repeat("я", 36)
	hash, err = bcrypt.GenerateFromPassword([]byte(maxLegacy), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := hasher.Compare(string(hash), maxLegacy+"я"); err == nil {
		t.Fatal("Compare() accepted a longer password with the same bcrypt prefix")
	}
}
