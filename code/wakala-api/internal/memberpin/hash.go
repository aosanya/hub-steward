package memberpin

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"

	"wakalaserver/internal/throttle"
)

const (
	MinPINLength     = 4
	MaxPINLength     = 6
	DefaultPINLength = MinPINLength
)

const (
	saltBytes    = 16
	keyBytes     = 32
	argonTime    = 2
	argonMemory  = 19 * 1024
	argonThreads = 1
)

var hashSlots = make(chan struct{}, throttle.MaxConcurrentPasswordHashes)

func ValidPIN(pin string) bool {
	if len(pin) < MinPINLength || len(pin) > MaxPINLength {
		return false
	}
	for i := 0; i < len(pin); i++ {
		if pin[i] < '0' || pin[i] > '9' {
			return false
		}
	}
	return true
}

func derive(pin string, salt []byte, time, memory uint32, threads uint8) []byte {
	hashSlots <- struct{}{}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(pin), salt, time, memory, threads, keyBytes)
}

func hashPIN(pin string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := derive(pin, salt, argonTime, argonMemory, argonThreads)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

func matchesHash(encoded, pin string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	got := derive(pin, salt, time, memory, threads)
	return subtle.ConstantTimeCompare(got, want) == 1
}

var absentHash = func() string {
	h, _ := hashPIN("0000")
	return h
}()

func AgainstNothing(pin string) {
	matchesHash(absentHash, pin)
}
