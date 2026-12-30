package fetch

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
)

// unlock undoes AES-128 in CBC mode with PKCS #7 padding.
func unlock(data, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errors.New("a locked piece has the wrong length")
	}
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(data, data)
	padding := int(data[len(data)-1])
	if padding == 0 || padding > aes.BlockSize {
		return nil, errors.New("a piece could not be unlocked")
	}
	return data[:len(data)-padding], nil
}
