package server

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// 密码哈希：与 Python 版 hash_password / verify_password 完全兼容
// 格式 pbkdf2_sha256$iterations$salt$dk.hex()
// ---------------------------------------------------------------------------

func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	const hLen = 32
	blocks := (keyLen + hLen - 1) / hLen
	out := make([]byte, 0, blocks*hLen)
	var counter [4]byte
	for i := 1; i <= blocks; i++ {
		binary.BigEndian.PutUint32(counter[:], uint32(i))
		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write(counter[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for j := 1; j < iter; j++ {
			mac = hmac.New(sha256.New, password)
			mac.Write(u)
			u = mac.Sum(nil)
			for k := range t {
				t[k] ^= u[k]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func hashPassword(plain string) string {
	const iter = 120000
	salt := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, salt)
	saltHex := hex.EncodeToString(salt)
	dk := pbkdf2SHA256([]byte(plain), []byte(saltHex), iter, 32)
	return fmt.Sprintf("pbkdf2_sha256$%d$%s$%s", iter, saltHex, hex.EncodeToString(dk))
}

func verifyPassword(plain, hashed string) bool {
	parts := strings.Split(hashed, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2_sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 || iter > 1000000 {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil {
		return false
	}
	got := pbkdf2SHA256([]byte(plain), []byte(parts[2]), iter, len(want))
	return hmac.Equal(got, want)
}

// ---------------------------------------------------------------------------
// JWT HS256：claim 与 PyJWT 版一致（sub / role / iat / exp / full_name）
// ---------------------------------------------------------------------------

type Claims struct {
	Sub      string `json:"sub"`
	Role     string `json:"role"`
	FullName string `json:"full_name,omitempty"`
	Iat      int64  `json:"iat"`
	Exp      int64  `json:"exp"`
}

func b64url(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func createToken(cfg *Config, subject, role, fullName string) string {
	header := b64url([]byte(`{"alg":"HS256","typ":"JWT"}`))
	now := time.Now().Unix()
	payload, _ := json.Marshal(Claims{
		Sub: subject, Role: role, FullName: fullName,
		Iat: now, Exp: now + int64(cfg.TokenHours)*3600,
	})
	body := header + "." + b64url(payload)
	mac := hmac.New(sha256.New, []byte(cfg.SecretKey))
	mac.Write([]byte(body))
	return body + "." + b64url(mac.Sum(nil))
}

func parseToken(cfg *Config, token string) (*Claims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("令牌格式非法")
	}
	mac := hmac.New(sha256.New, []byte(cfg.SecretKey))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil, errors.New("签名校验失败")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.Exp > 0 && time.Now().Unix() > c.Exp {
		return nil, errors.New("令牌已过期")
	}
	if c.Sub == "" {
		return nil, errors.New("令牌缺少主体")
	}
	return &c, nil
}

// ---------------------------------------------------------------------------
// Fernet：AES-128-CBC + HMAC-SHA256，格式与 cryptography.fernet 完全一致
// ---------------------------------------------------------------------------

type cryptor struct {
	signKey  []byte
	encKey   []byte
}

func newCryptor(key string) (*cryptor, error) {
	raw, err := base64.URLEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(strings.TrimSpace(key))
	}
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("FERNET 密钥非法（应为 44 字节 base64）: %v", err)
	}
	return &cryptor{signKey: raw[:16], encKey: raw[16:]}, nil
}

func pkcs7Pad(b []byte, blockSize int) []byte {
	n := blockSize - len(b)%blockSize
	for i := 0; i < n; i++ {
		b = append(b, byte(n))
	}
	return b
}

func pkcs7Unpad(b []byte, blockSize int) ([]byte, error) {
	if len(b) == 0 || len(b)%blockSize != 0 {
		return nil, errors.New("密文长度非法")
	}
	n := int(b[len(b)-1])
	if n <= 0 || n > blockSize || n > len(b) {
		return nil, errors.New("填充非法")
	}
	for _, v := range b[len(b)-n:] {
		if int(v) != n {
			return nil, errors.New("填充非法")
		}
	}
	return b[:len(b)-n], nil
}

func (c *cryptor) encrypt(plain string) string {
	block, err := aes.NewCipher(c.encKey)
	if err != nil {
		return ""
	}
	iv := make([]byte, aes.BlockSize)
	_, _ = io.ReadFull(rand.Reader, iv)
	data := pkcs7Pad([]byte(plain), aes.BlockSize)
	ciphertext := make([]byte, len(data))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, data)

	token := make([]byte, 1+8+aes.BlockSize+len(ciphertext))
	token[0] = 0x80
	binary.BigEndian.PutUint64(token[1:9], uint64(time.Now().Unix()))
	copy(token[9:25], iv)
	copy(token[25:], ciphertext)
	mac := hmac.New(sha256.New, c.signKey)
	mac.Write(token)
	token = append(token, mac.Sum(nil)...)
	return base64.URLEncoding.EncodeToString(token)
}

func (c *cryptor) decrypt(token string) string {
	if token == "" {
		return ""
	}
	raw, err := base64.URLEncoding.DecodeString(token)
	if err != nil {
		return ""
	}
	if len(raw) < 57 {
		return ""
	}
	body, sig := raw[:len(raw)-32], raw[len(raw)-32:]
	mac := hmac.New(sha256.New, c.signKey)
	mac.Write(body)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return ""
	}
	if body[0] != 0x80 {
		return ""
	}
	block, err := aes.NewCipher(c.encKey)
	if err != nil {
		return ""
	}
	iv := body[9:25]
	ciphertext := body[25:]
	out := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, ciphertext)
	out, err = pkcs7Unpad(out, aes.BlockSize)
	if err != nil {
		return ""
	}
	return string(out)
}

func generateFernetKey() string {
	b := make([]byte, 32)
	_, _ = io.ReadFull(rand.Reader, b)
	return base64.URLEncoding.EncodeToString(b)
}

func maskSecret(plain string, keep int) string {
	if plain == "" {
		return ""
	}
	runes := []rune(plain)
	if len(runes) <= keep {
		return strings.Repeat("*", len(runes))
	}
	return strings.Repeat("*", len(runes)-keep) + string(runes[len(runes)-keep:])
}

func roleLevel(role string) int {
	switch role {
	case "admin":
		return 3
	case "operator":
		return 2
	case "readonly":
		return 1
	}
	return 0
}

func hasPermission(role, required string) bool {
	return roleLevel(role) >= roleLevel(required)
}

func randomToken(nbytes int) string {
	b := make([]byte, nbytes)
	_, _ = io.ReadFull(rand.Reader, b)
	return hex.EncodeToString(b)
}
