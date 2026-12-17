package user

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	iterations uint32 = 2
	memory     uint32 = 19456
	threads    uint8  = 1
	keyLen     uint32 = 32
)

var dummyHash = hashPassword("")

func checkPassword(password, passwordHash string) (bool, error) {
	parts := strings.Split(passwordHash, "$")
	if len(parts) != 6 {
		return false, fmt.Errorf("incorrect password hash")
	}

	if parts[0] != "" {
		return false, fmt.Errorf("incorrect password hash")
	}

	if parts[1] != "argon2id" {
		return false, fmt.Errorf("incorrect hashing algorithm")
	}

	if fmt.Sprintf("v=%d", argon2.Version) != parts[2] {
		return false, fmt.Errorf("incorrect version hashing algorithm")
	}

	var memory, iterations uint32
	var threads uint8
	_, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads)
	if err != nil {
		return false, fmt.Errorf("incorrect hashing algorithm params: %w", err)
	}

	if (memory < 19456 || memory > 38912) ||
		(iterations < 1 || iterations > 10) ||
		(threads < 1 || threads > 5) {
		return false, fmt.Errorf("incorrect hashing algorithm params")
	}

	if fmt.Sprintf("m=%d,t=%d,p=%d", memory, iterations, threads) != parts[3] {
		return false, fmt.Errorf("incorrect hashing algorithm params")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("incorrect salt: %w", err)
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("incorrect hash: %w", err)
	}

	if len(salt) != 16 || len(hash) != int(keyLen) {
		return false, fmt.Errorf("incorrect hashing algorithm params")
	}

	hashUserPass := argon2.IDKey([]byte(password), salt, iterations, memory, threads, keyLen)
	return subtle.ConstantTimeCompare(hash, hashUserPass) == 1, nil

}

func hashPassword(pass string) string {
	salt := make([]byte, 16)
	rand.Read(salt)

	passHash := argon2.IDKey([]byte(pass), salt, iterations, memory, threads, keyLen)

	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(passHash)

	h := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, threads, encodedSalt, encodedHash)
	return h
}
