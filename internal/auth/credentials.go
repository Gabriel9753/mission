package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"

	"golang.org/x/crypto/argon2"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{2,31}$`)

func Username(input string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(input))
	if !usernamePattern.MatchString(normalized) {
		return "", errors.New("Der Benutzername braucht 3 bis 32 Zeichen aus a–z, 0–9, Bindestrich oder Unterstrich. Er beginnt mit einem Buchstaben oder einer Zahl.")
	}
	return normalized, nil
}

func ValidatePassword(password string) error {
	if password == "" {
		return errors.New("Gib ein Passwort ein.")
	}
	if len(password) > 1024 {
		return errors.New("Das Passwort darf höchstens 1024 Bytes lang sein.")
	}
	return nil
}

const saltSize = 16
const keySize = 32

func HashPassword(password string) []byte {
	salt := make([]byte, saltSize)
	rand.Read(salt)
	return append(salt, passwordKey(password, salt)...)
}

func VerifyPassword(password string, encoded []byte) bool {
	if len(encoded) != saltSize+keySize {
		return false
	}
	key := passwordKey(password, encoded[:saltSize])
	return subtle.ConstantTimeCompare(encoded[saltSize:], key) == 1
}

func passwordKey(password string, salt []byte) []byte {
	return argon2.IDKey([]byte(password), salt, 3, 32*1024, 1, keySize)
}

func NewToken() (string, []byte) {
	data := make([]byte, 32)
	rand.Read(data)
	token := base64.RawURLEncoding.EncodeToString(data)
	return token, TokenHash(token)
}

func TokenHash(token string) []byte {
	if len(token) != 43 {
		return nil
	}
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}
