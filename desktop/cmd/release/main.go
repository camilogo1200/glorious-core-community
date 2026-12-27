// Run from desktop to create a signing key once or sign the final installer.
// Only the public key goes into a release build.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"gmmkctl/desktop/internal/update"
)

func main() {
	path := flag.String("key", "", "private seed file kept outside the project")
	create := flag.Bool("init", false, "create a new seed file and print its public key")
	flag.Parse()
	if *path == "" {
		log.Fatal("provide -key with a private seed file path")
	}
	if *create {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		file, err := os.OpenFile(*path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		check(err)
		_, err = file.Write(private.Seed())
		check(err)
		check(file.Close())
		fmt.Println(base64.StdEncoding.EncodeToString(public))
		return
	}
	seed, err := os.ReadFile(*path)
	check(err)
	if len(seed) != ed25519.SeedSize {
		log.Fatal("expected a 32-byte seed")
	}
	v, err := os.ReadFile("version.txt")
	check(err)
	version := strings.TrimSpace(string(v))
	setup, err := os.Open(filepath.Join("..", "bin", update.Filename(version)))
	check(err)
	defer setup.Close()
	key := ed25519.NewKeyFromSeed(seed)
	data, err := update.Sign(version, setup, key)
	check(err)
	check(os.WriteFile(filepath.Join("..", "bin", "windows-x64.json"), data, 0644))
	fmt.Println("Signed", setup.Name(), "with public key", base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
