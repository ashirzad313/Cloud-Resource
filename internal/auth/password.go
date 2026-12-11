package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
)

const passwordIterations = 600000

// hashPassword stores the algorithm, cost, salt and derived key together.
// A new random salt is generated for every account.
func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	key, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", fmt.Errorf("derive password hash: %w", err)
	}

	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s",
		passwordIterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// verifyPassword reuses the saved parameters and compares derived keys in constant time.
func verifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false, fmt.Errorf("invalid stored password format")
	}
	iterations, err := strconv.Atoi(parts[1])
	// Accept only the current cost until a deliberate cost migration is implemented.
	if err != nil || iterations != passwordIterations {
		return false, fmt.Errorf("unsupported stored password cost")
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(parts[2])
	if err != nil || len(salt) != 16 {
		return false, fmt.Errorf("invalid stored password salt")
	}
	expected, err := base64.RawStdEncoding.Strict().DecodeString(parts[3])
	if err != nil || len(expected) != 32 {
		return false, fmt.Errorf("invalid stored password key")
	}
	actual, err := pbkdf2.Key(sha256.New, password, salt, iterations, len(expected))
	if err != nil {
		return false, fmt.Errorf("derive password key: %w", err)
	}
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// A missing account still incurs the same password derivation cost.
// This is not a real account credential; a match is never accepted.
const dummyHash = "pbkdf2-sha256$600000$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
