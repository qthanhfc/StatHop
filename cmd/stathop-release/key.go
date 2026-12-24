package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"

	"golang.org/x/crypto/nacl/secretbox"
	"golang.org/x/crypto/scrypt"
)

const (
	keyTitle    = "StatHop release signing key 1"
	minPassword = 10
	saltSize    = 16
	nonceSize   = 24
)

func keyFromPassword(password string, salt []byte) (*[32]byte, error) {
	// About a quarter of a gigabyte for each guess.
	derived, err := scrypt.Key([]byte(password), salt, 1<<18, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	return (*[32]byte)(derived), nil
}

func sealKey(private ed25519.PrivateKey, password string) ([]byte, error) {
	random := make([]byte, saltSize+nonceSize)
	if _, err := rand.Read(random); err != nil {
		return nil, err
	}
	key, err := keyFromPassword(password, random[:saltSize])
	if err != nil {
		return nil, err
	}
	sealed := secretbox.Seal(random, private.Seed(), (*[nonceSize]byte)(random[saltSize:]), key)
	return []byte(keyTitle + "\n" + base64.StdEncoding.EncodeToString(sealed) + "\n"), nil
}

func openKey(file []byte, password string) (ed25519.PrivateKey, error) {
	title, text, _ := strings.Cut(strings.ReplaceAll(string(file), "\r", ""), "\n")
	sealed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if title != keyTitle || err != nil || len(sealed) < saltSize+nonceSize {
		return nil, errors.New("tệp khóa riêng bị hỏng")
	}
	key, err := keyFromPassword(password, sealed[:saltSize])
	if err != nil {
		return nil, err
	}
	seed, ok := secretbox.Open(nil, sealed[saltSize+nonceSize:], (*[nonceSize]byte)(sealed[saltSize:]), key)
	if !ok || len(seed) != ed25519.SeedSize {
		return nil, errors.New("sai mật khẩu")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
