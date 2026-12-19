package main

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestE2EKeyDerivationMatchesVector(t *testing.T) {
	seedA := make([]byte, 32)
	seedB := make([]byte, 32)
	for i := range seedA {
		seedA[i] = byte(i)
		seedB[i] = byte(i + 32)
	}
	privA, err := ecdh.X25519().NewPrivateKey(seedA)
	if err != nil {
		t.Fatal(err)
	}
	privB, err := ecdh.X25519().NewPrivateKey(seedB)
	if err != nil {
		t.Fatal(err)
	}
	a := &remoteRuntime{e2ePriv: privA}
	b := &remoteRuntime{e2ePriv: privB}
	a.setMobileE2EPub(base64.StdEncoding.EncodeToString(privB.PublicKey().Bytes()))
	b.setMobileE2EPub(base64.StdEncoding.EncodeToString(privA.PublicKey().Bytes()))
	if len(a.e2eKey) != 32 || len(b.e2eKey) != 32 {
		t.Fatalf("derived keys missing: %d %d", len(a.e2eKey), len(b.e2eKey))
	}
	if !bytes.Equal(a.e2eKey, b.e2eKey) {
		t.Fatal("derived keys do not match")
	}
	want, err := hex.DecodeString("5003f07d00d70fdcf171006b3936c7d69b4095cdeb6d0ea4de60e52b0dbfdfd5")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.e2eKey, want) {
		t.Fatalf("derived key = %x, want %x", a.e2eKey, want)
	}
	sealed, done := a.e2eEncrypt([]byte("gizli kare verisi"))
	if !done {
		t.Fatal("encrypt not active")
	}
	opened, done := b.e2eDecrypt(sealed)
	if !done || string(opened) != "gizli kare verisi" {
		t.Fatalf("decrypt = %q done=%v", opened, done)
	}
	if bytes.Contains(sealed, []byte("gizli")) {
		t.Fatal("ciphertext leaks plaintext")
	}
}
