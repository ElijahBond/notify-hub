package user

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	iterations uint32 = 2
	memory     uint32 = 19456
	threads    uint8  = 1
	keyLen     uint32 = 32
)

func hashPassword(pass string) string {
	salt := make([]byte, 16)
	rand.Read(salt)

	passHash := argon2.IDKey([]byte(pass), salt, iterations, memory, threads, keyLen)

	encodedSalt := base64.RawStdEncoding.EncodeToString(salt)
	encodedHash := base64.RawStdEncoding.EncodeToString(passHash)

	h := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, memory, iterations, threads, encodedSalt, encodedHash)
	return h
}
