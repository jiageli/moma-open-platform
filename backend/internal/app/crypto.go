package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`sk-[A-Za-z0-9_\-]{6,}`),
	regexp.MustCompile(`sksec-[A-Za-z0-9_\-]{6,}`),
	regexp.MustCompile(`(?i)bearer\s+[A-Za-z0-9_\-\.:=]{6,}`),
	regexp.MustCompile(`(?i)authorization\s*[:=]\s*[^\s,;]+`),
	regexp.MustCompile(`(?i)MOMA_LLM_API_KEY\s*[:=]\s*[^\s,;]+`),
	regexp.MustCompile(`(?i)(password|passwd|pwd)\s*[:=]\s*[^\s,;]+`),
}

func encryptionKey() []byte {
	raw := strings.TrimSpace(os.Getenv("MOMA_SECRET_ENC_KEY"))
	if raw == "" {
		raw = "moma-platform-local-encryption-v1"
	}
	sum := sha256.Sum256([]byte("moma-enc:" + raw))
	return sum[:]
}

func hmacPepper() []byte {
	sum := sha256.Sum256(append([]byte("moma-pepper:"), encryptionKey()...))
	return sum[:]
}

func encryptSecret(plain string) string {
	if plain == "" {
		return ""
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return ""
	}
	out := gcm.Seal(nonce, nonce, []byte(plain), nil)
	return "enc:v1:" + base64.RawURLEncoding.EncodeToString(out)
}

func decryptSecret(enc string) string {
	if enc == "" {
		return ""
	}
	if !strings.HasPrefix(enc, "enc:v1:") {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(enc, "enc:v1:"))
	if err != nil {
		return ""
	}
	block, err := aes.NewCipher(encryptionKey())
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	if len(raw) < gcm.NonceSize() {
		return ""
	}
	nonce, data := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, data, nil)
	if err != nil {
		return ""
	}
	return string(plain)
}

func hashSecret(prefix, value string) string {
	mac := hmac.New(sha256.New, hmacPepper())
	mac.Write([]byte(prefix))
	mac.Write([]byte("|"))
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

func hmacHex(secret, data string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return hex.EncodeToString(mac.Sum(nil))
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d", len(buf)))))
	}
	return hex.EncodeToString(buf)
}

func maskKeyPrefix(key string) string {
	if len(key) <= 4 {
		return "sk-****"
	}
	return "sk-****" + key[len(key)-4:]
}

func maskCredPrefix(cred string) string {
	if len(cred) <= 4 {
		return "cred-****"
	}
	return "cred-****" + cred[len(cred)-4:]
}

func maskAuth(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "bearer ") || strings.HasPrefix(lower, "token ") {
		parts := strings.SplitN(raw, " ", 2)
		return parts[0] + " ****"
	}
	if len(raw) <= 4 {
		return "****"
	}
	return "****" + raw[len(raw)-4:]
}

func sanitizeExcerpt(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	for _, pat := range secretPatterns {
		s = pat.ReplaceAllString(s, "[redacted]")
	}
	if key := strings.TrimSpace(os.Getenv("MOMA_LLM_API_KEY")); len(key) >= 8 {
		s = strings.ReplaceAll(s, key, "[redacted]")
	}
	if maxRunes > 0 && utf8.RuneCountInString(s) > maxRunes {
		r := []rune(s)
		s = string(r[:maxRunes]) + "…"
	}
	return s
}
