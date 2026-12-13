package vpn

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
		"encoding/base64"
	"errors"
	"io"
	"os"
)

func encryptionKey() ([]byte, error) {
	const keyPath = "/etc/x-ui/vpn-credentials.key"
	key, err := os.ReadFile(keyPath)
	if err == nil {
		if len(key) != 32 {
			return nil, errors.New("VPN credential key file has an invalid length")
		}
		_ = os.Chmod(keyPath, 0600)
		return key, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	if err = os.MkdirAll("/etc/x-ui", 0700); err != nil {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err = rand.Read(key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if os.IsExist(err) {
		key, err = os.ReadFile(keyPath)
		if err != nil { return nil, err }
		if len(key) != 32 { return nil, errors.New("VPN credential key file has an invalid length") }
		return key, nil
	}
	if err != nil { return nil, err }
	if _, err = f.Write(key); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	return key, nil
}

// EncryptSecret encrypts credentials at rest using a dedicated 0600 key file.
func EncryptSecret(plain string) (string, error) {
	key, err := encryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plain), []byte("vpn-ui-credentials-v1"))
	return base64.RawStdEncoding.EncodeToString(sealed), nil
}

// DecryptSecret decrypts a credential previously stored by EncryptSecret.
func DecryptSecret(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	key, err := encryptionKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	sealed, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	if len(sealed) < gcm.NonceSize() {
		return "", errors.New("encrypted credential is truncated")
	}
	nonce, ciphertext := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte("vpn-ui-credentials-v1"))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
