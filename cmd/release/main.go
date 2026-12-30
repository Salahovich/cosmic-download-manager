// Release does the parts of a new version that are not building it. Run it from
// the folder of the project:
//
//	go run ./cmd/release key ../cosmic.key
//	    makes the key that signs updates, once. Everyone who has this file can
//	    replace Cosmic on every computer, so it must never be in the project.
//	go run ./cmd/release version 0.2.0
//	    writes the version everywhere, and makes room for it in CHANGELOG.md.
//	go run ./cmd/release notes
//	    prints what is new in this version.
//	go run ./cmd/release feed -url https://…
//	    writes bin/latest.json for the installer in bin. The key is in COSMIC_UPDATE_KEY, or in the file after -key.
//
// GitHub does the last two by itself, see .github/workflows/release.yml.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Salahovich/cosmic-download-manager/internal/update"
	"golang.org/x/mod/semver"
)

const (
	details  = "frontend/package.json"
	feedFile = "internal/update/feed.json"
	// keyName is where GitHub puts the key, so that it is never in a file there.
	keyName = "COSMIC_UPDATE_KEY"
	usage   = "say key, version, notes or feed"
)

// places are the files with the version, and what stands around it.
var places = map[string]string{
	details:                              `(?m)^(  "version": ")[^"]+(")`,
	"frontend/package-lock.json":         `("name": "cosmic-download-manager",\s+"version": ")[^"]+(")`,
	"build/config.yml":                   `(?m)^(  version: ")[^"]+(")`,
	"build/windows/info.json":            `("(?:file_version|product_version|FileVersion|ProductVersion)": ")[^"]+(")`,
	"build/windows/wails.exe.manifest":   `(name="com\.salahovich\.cosmic" version=")[^"]+(")`,
	"build/windows/nsis/wails_tools.nsh": `(!define INFO_PRODUCTVERSION ")[^"]+(")`,
}

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal(usage)
	}
	var err error
	switch arguments := os.Args[2:]; os.Args[1] {
	case "key":
		err = makeKey(arguments)
	case "version":
		err = setVersion(arguments)
	case "notes":
		err = printNotes()
	case "feed":
		err = makeFeed(arguments)
	default:
		err = errors.New(usage)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func makeKey(arguments []string) error {
	if len(arguments) != 1 {
		return errors.New("say where to put the key")
	}
	path, err := filepath.Abs(arguments[0])
	if err != nil {
		return err
	}
	project, err := filepath.Abs(".")
	if err != nil {
		return err
	}
	if inside, err := filepath.Rel(project, path); err == nil && inside != ".." && !strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return errors.New("the key must not be in the project")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	// A new key would leave everyone who has Cosmic without updates, so it never replaces one.
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(update.EncodeKey(private)); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	feed := update.BuiltIn()
	feed.Key = public
	text, err := json.MarshalIndent(feed, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(feedFile, append(text, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Println("Keep a copy of", path, "in a safe place. Without it, nobody gets updates any more.")
	return nil
}

func setVersion(arguments []string) error {
	if len(arguments) != 1 || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(arguments[0]) {
		return errors.New("say the version, like 0.2.0")
	}
	for path, pattern := range places {
		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		expression := regexp.MustCompile(pattern)
		if !expression.Match(text) {
			return fmt.Errorf("%s has no version", path)
		}
		if err := os.WriteFile(path, expression.ReplaceAll(text, []byte("${1}"+arguments[0]+"${2}")), 0o644); err != nil {
			return err
		}
	}
	text, err := readText(changelog)
	if err != nil {
		return err
	}
	return os.WriteFile(changelog, []byte(withPart(text, arguments[0])), 0o644)
}

func version() (string, error) {
	text, err := os.ReadFile(details)
	if err != nil {
		return "", err
	}
	var project struct{ Version string }
	if err := json.Unmarshal(text, &project); err != nil {
		return "", err
	}
	if !semver.IsValid("v" + project.Version) {
		return "", errors.New("the version in " + details + " is wrong")
	}
	return project.Version, nil
}

func makeFeed(arguments []string) error {
	flags := flag.NewFlagSet("feed", flag.ExitOnError)
	keyFile := flags.String("key", "", "the file with the key, instead of "+keyName)
	folder := flags.String("url", "", "the address of the folder that the installer is uploaded to")
	_ = flags.Parse(arguments)
	if *folder == "" {
		return errors.New("say -url")
	}
	news, err := notes()
	if err != nil {
		return err
	}
	text := []byte(os.Getenv(keyName))
	if *keyFile != "" {
		if text, err = os.ReadFile(*keyFile); err != nil {
			return err
		}
	}
	key, err := update.DecodeKey(text)
	if err != nil {
		return err
	}
	number, err := version()
	if err != nil {
		return err
	}
	name := "Cosmic-" + number + "-setup.exe"
	address, err := url.JoinPath(*folder, name)
	if err != nil {
		return err
	}
	release := update.Release{Version: number, URL: address, Notes: news}
	if release.Size, release.SHA256, err = sum(filepath.Join("bin", name)); err != nil {
		return err
	}
	signed, err := update.Sign(release, key)
	if err != nil {
		return err
	}
	// What Cosmic would refuse must not be uploaded.
	if _, err := update.Open(signed, update.BuiltIn().Key); err != nil {
		return fmt.Errorf("the Cosmic of this project would refuse it: %w", err)
	}
	return os.WriteFile(filepath.Join("bin", "latest.json"), append(signed, '\n'), 0o644)
}

func sum(path string) (int64, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer file.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, file)
	return size, hex.EncodeToString(hash.Sum(nil)), err
}
