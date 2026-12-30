package update

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"

	"golang.org/x/mod/semver"
)

// Release is one version, as the feed describes it.
type Release struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Size    int64  `json:"size"`
	// SHA256 is in small hex letters.
	SHA256 string `json:"sha256"`
	// Notes say what is new, one sentence each.
	Notes []string `json:"notes"`
}

// Signed is the feed: the text of a release, and the signature of exactly that text.
type Signed struct {
	Release   string `json:"release"`
	Signature []byte `json:"signature"`
}

// Feed says where to look, and whose signature counts. Without both, there are no updates.
type Feed struct {
	Address string `json:"address"`
	// Key is an ed25519 public key.
	Key []byte `json:"key"`
}

//go:embed feed.json
var feed []byte

// BuiltIn is the feed of this program.
func BuiltIn() Feed {
	var f Feed
	if err := json.Unmarshal(feed, &f); err != nil {
		return Feed{}
	}
	return f
}

// checkAddress only allows this computer without encryption, for tests.
func checkAddress(address *url.URL) error {
	if address.Scheme != "https" && address.Hostname() != "127.0.0.1" {
		return errors.New("the address is not encrypted")
	}
	return nil
}

// Open checks the signature of a feed and returns the release in it.
func Open(text []byte, key ed25519.PublicKey) (Release, error) {
	var signed Signed
	if err := json.Unmarshal(text, &signed); err != nil {
		return Release{}, errors.New("the answer makes no sense")
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, []byte(signed.Release), signed.Signature) {
		return Release{}, errors.New("its signature is wrong")
	}
	var release Release
	if err := json.Unmarshal([]byte(signed.Release), &release); err != nil {
		return Release{}, errors.New("the answer makes no sense")
	}
	address, err := url.Parse(release.URL)
	if err != nil || !semver.IsValid("v"+release.Version) || release.Size <= 0 || release.Size > largest || len(release.SHA256) != sha256.Size*2 {
		return Release{}, errors.New("the answer makes no sense")
	}
	return release, checkAddress(address)
}

// Sign makes the feed for a release.
func Sign(release Release, key ed25519.PrivateKey) ([]byte, error) {
	text, err := json.Marshal(release)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(Signed{Release: string(text), Signature: ed25519.Sign(key, text)}, "", "  ")
}

// EncodeKey and DecodeKey are for the file with the private key.
func EncodeKey(key ed25519.PrivateKey) []byte {
	return []byte(base64.StdEncoding.EncodeToString(key.Seed()) + "\n")
}

func DecodeKey(text []byte) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(text)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("this is not a key")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}
