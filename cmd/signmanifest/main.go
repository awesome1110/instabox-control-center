package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"os"

	"instabox.local/controlcenter/internal/update"
)

func main() {
	keyPath := flag.String("key", "", "Ed25519 PKCS#8 private-key PEM (keep this offline)")
	payloadPath := flag.String("payload", "", "JSON release manifest payload")
	outPath := flag.String("out", "manifest.signed.json", "output signed envelope")
	flag.Parse()
	if *keyPath == "" || *payloadPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	keyBytes, err := os.ReadFile(*keyPath)
	fatalIf(err)
	block, _ := pem.Decode(keyBytes)
	if block == nil {
		fatalIf(fmt.Errorf("private key PEM is invalid"))
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	fatalIf(err)
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		fatalIf(fmt.Errorf("private key is not Ed25519"))
	}
	payload, err := os.ReadFile(*payloadPath)
	fatalIf(err)
	signed, err := update.SignEnvelope(payload, key)
	fatalIf(err)
	fatalIf(os.WriteFile(*outPath, signed, 0644))
	fmt.Println("Signed manifest written to", *outPath)
}
func fatalIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
