// Command vapidkeys prints a fresh VAPID key pair in .env format.
// Keep the private key out of git: put it in .env or the host's secret store.
package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

func main() {
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vapidkeys:", err)
		os.Exit(1)
	}
	enc := base64.RawURLEncoding
	fmt.Println("VAPID_PUBLIC_KEY=" + enc.EncodeToString(key.PublicKey().Bytes()))
	fmt.Println("VAPID_PRIVATE_KEY=" + enc.EncodeToString(key.Bytes()))
}
