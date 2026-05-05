package utils

import (
	"crypto/rand"
	"errors"
)

const tempPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// GenerateTemporaryPassword returns a random printable password (ambiguous chars omitted).
func GenerateTemporaryPassword(length int) (string, error) {
	if length < 8 {
		return "", errors.New("temporary password length must be at least 8")
	}
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	out := make([]byte, length)
	for i := range bytes {
		out[i] = tempPasswordAlphabet[int(bytes[i])%len(tempPasswordAlphabet)]
	}
	return string(out), nil
}
