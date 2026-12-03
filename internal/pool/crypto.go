// Key sealing for the model pool.
//
// Format is byte-compatible with waiyu-baodian's sealSecret:
//
//	v1:<iv>:<tag>:<ciphertext>   (each part base64url, no padding)
//
// This is what lets the migration script decrypt a key with the baodian master
// key and re-seal it with the console master key without the plaintext ever
// touching the disk: AES-256-GCM, 12-byte IV, 16-byte tag.
package pool

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
)

const (
	secretVersion = "v1"
	keyBytesLen   = 32
	ivBytesLen    = 12
	tagBytesLen   = 16
)

var (
	base64Pattern  = regexp.MustCompile(`^[A-Za-z0-9+/=]+$`)
	hexKeyPattern  = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// normalizeKey mirrors secret.ts: 64 hex chars → raw bytes; base64 decoding to
// exactly 32 bytes → raw bytes; anything else is a passphrase → sha256.
func normalizeKey(raw string) []byte {
	text := strings.TrimSpace(raw)
	if hexKeyPattern.MatchString(text) {
		if decoded, err := hex.DecodeString(text); err == nil {
			return decoded
		}
	}
	if base64Pattern.MatchString(text) {
		if decoded, err := base64.StdEncoding.DecodeString(text); err == nil && len(decoded) == keyBytesLen {
			return decoded
		}
	}
	sum := sha256.Sum256([]byte(text))
	return sum[:]
}

func gcm(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Seal encrypts plain into the v1 wire format.
func Seal(key []byte, plain string) string {
	if plain == "" {
		return ""
	}
	aead, err := gcm(key)
	if err != nil {
		return ""
	}
	iv := make([]byte, ivBytesLen)
	if _, err := rand.Read(iv); err != nil {
		return ""
	}
	sealed := aead.Seal(nil, iv, []byte(plain), nil)
	ciphertext := sealed[:len(sealed)-tagBytesLen]
	tag := sealed[len(sealed)-tagBytesLen:]
	return strings.Join([]string{
		secretVersion,
		base64.RawURLEncoding.EncodeToString(iv),
		base64.RawURLEncoding.EncodeToString(tag),
		base64.RawURLEncoding.EncodeToString(ciphertext),
	}, ":")
}

// Open decrypts a v1 blob. Unprefixed input is treated as plaintext for a
// smooth migration, matching openSecret in the TS codebase.
func Open(key []byte, blob string) (string, error) {
	text := strings.TrimSpace(blob)
	if text == "" {
		return "", nil
	}
	parts := strings.Split(text, ":")
	if len(parts) == 1 {
		return text, nil
	}
	if len(parts) != 4 || parts[0] != secretVersion {
		return "", errors.New("密钥格式无法识别")
	}
	iv, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", errors.New("密钥格式无法识别")
	}
	tag, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return "", errors.New("密钥格式无法识别")
	}
	ciphertext, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		return "", errors.New("密钥格式无法识别")
	}
	aead, err := gcm(key)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, iv, append(ciphertext, tag...), nil)
	if err != nil {
		return "", errors.New("无法解密：主密钥可能已更换")
	}
	return string(plain), nil
}
