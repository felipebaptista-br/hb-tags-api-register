package auth

import (
	"crypto/rand"
	"fmt"
	"math/big"

	"golang.org/x/crypto/bcrypt"
)

const (
	bcryptCost       = bcrypt.DefaultCost
	emailCodeLength  = 6
	accessCodeLength = 8
	digitAlphabet    = "0123456789"
)

// HashPassword returns a bcrypt hash of the password.
func HashPassword(password string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// CheckPassword reports whether password matches the bcrypt hash.
func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// HashSecret hashes an access code or email challenge code.
func HashSecret(secret string) (string, error) {
	return HashPassword(secret)
}

// CheckSecret reports whether secret matches the bcrypt hash.
func CheckSecret(hash, secret string) bool {
	return CheckPassword(hash, secret)
}

// GenerateEmailCode returns a 6-digit numeric code.
func GenerateEmailCode() (string, error) {
	return randomFrom(digitAlphabet, emailCodeLength)
}

// GenerateAccessCode returns an 8-character code from the tag alphabet.
func GenerateAccessCode(alphabet string) (string, error) {
	if alphabet == "" {
		return "", fmt.Errorf("alphabet required")
	}
	return randomFrom(alphabet, accessCodeLength)
}

func randomFrom(alphabet string, length int) (string, error) {
	limit := big.NewInt(int64(len(alphabet)))
	buf := make([]byte, length)
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		buf[i] = alphabet[n.Int64()]
	}
	return string(buf), nil
}
