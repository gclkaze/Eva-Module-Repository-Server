package services

// Signed releases (Q8-13): accept signs the release with the server's ed25519 key,
// the Wizard verifies the signature with the public keys it is configured with.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
)

const (
	// SigningKeyEnv names the environment variable of the signing key: the base64 of an ed25519 seed.
	SigningKeyEnv = "MODREPO_SIGNING_KEY"
	// publicKeysEnv is the Wizard's variable for the public keys, the name generate-signing-key writes that half under.
	publicKeysEnv = "APP_MODULE_REPOSITORY_SIGNING_PUBLIC_KEYS"
)

// ErrReleaseFileChanged refuses the accept of a release whose stored file is not the one that was submitted.
var ErrReleaseFileChanged = errors.New("release_file_changed: the stored release file is not the one that was submitted")

// SigningKeyFromEnv is the signing key, nil when the variable is unset, or an error naming the variable
// (never the value) when it holds no ed25519 seed.
func SigningKeyFromEnv() (ed25519.PrivateKey, error) {
	v := strings.TrimSpace(os.Getenv(SigningKeyEnv))
	if v == "" {
		return nil, nil
	}
	seed, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s must be the base64 of a %d-byte ed25519 seed", SigningKeyEnv, ed25519.SeedSize)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// SignedMessage is what a release signature covers. channel is "general" or "org:<org id>". The Wizard
// builds the same bytes (eva-wizard internal/modulerepo).
func SignedMessage(channel, name, version, sha string) []byte {
	return []byte(strings.Join([]string{"eva-module-v1", channel, name, version, strings.ToLower(sha)}, "\n"))
}

// GenerateSigningKey writes a new key pair into dir, one file per half, named after the variable that takes
// it, and returns the two paths. It never overwrites a file.
func GenerateSigningKey(dir string) (private string, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	private, public = filepath.Join(dir, SigningKeyEnv), filepath.Join(dir, publicKeysEnv)
	for path, value := range map[string][]byte{private: priv.Seed(), public: pub} {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return "", "", err
		}
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(value))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return "", "", err
		}
	}
	return private, public, nil
}

// SetSigningKey turns signing on; with nil releases are accepted unsigned.
func (s *ReleaseService) SetSigningKey(key ed25519.PrivateKey) {
	s.signingKey = key
}

// sign hashes the stored dist file of rel again, refuses one that differs from the row, and answers the
// release's signature: "" without a key, or for a release that has no sha256.
func (s *ReleaseService) sign(rel *models.ModuleRelease) (string, error) {
	if rel.Sha256 == "" {
		return "", nil
	}
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		return "", err
	}
	if mod == nil {
		return "", fmt.Errorf("couldn't find the module of release %d", rel.ID)
	}
	path, err := s.moduleService.ReleaseFile(mod, rel, s.defaultDistFilename)
	if err != nil {
		return "", fmt.Errorf("release %d: %w", rel.ID, ErrReleaseFileChanged)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		return "", err
	}
	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), rel.Sha256) {
		return "", fmt.Errorf("release %d: %w", rel.ID, ErrReleaseFileChanged)
	}
	if s.signingKey == nil {
		return "", nil
	}
	channel := "general"
	if mod.Owner.IsOrganization() {
		channel = "org:" + mod.Owner.OrgRef
	}
	msg := SignedMessage(channel, mod.RepoName, rel.Version, rel.Sha256)
	return base64.StdEncoding.EncodeToString(ed25519.Sign(s.signingKey, msg)), nil
}

// UnsignedNotice is the line logged at start when signing is on and accepted releases have no signature
// (accepted before signing: run sign-releases); "" otherwise. It names a count only.
func (s *ReleaseService) UnsignedNotice() (string, error) {
	if s.signingKey == nil {
		return "", nil
	}
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		return "", err
	}
	releases, err := s.repo.GetReleasesWithStatus(st.ID)
	if err != nil {
		return "", err
	}
	unsigned := 0
	for i := range releases {
		if releases[i].Signature == "" {
			unsigned++
		}
	}
	if unsigned == 0 {
		return "", nil
	}
	return fmt.Sprintf("unsigned accepted releases: %d; a Wizard with signing keys refuses them until sign-releases runs", unsigned), nil
}

// SignAcceptedReleases signs every accepted release with the current key (releases accepted before
// signing, or after a key rotation). A release that cannot be signed is left as it is and its id answered.
func (s *ReleaseService) SignAcceptedReleases() (signed int, skipped []uint, err error) {
	if s.signingKey == nil {
		return 0, nil, fmt.Errorf("%s is not set: there is no key to sign with", SigningKeyEnv)
	}
	st, err := s.statusRepo.GetStatus(repositories.Accepted)
	if err != nil {
		return 0, nil, err
	}
	releases, err := s.repo.GetReleasesWithStatus(st.ID)
	if err != nil {
		return 0, nil, err
	}
	for i := range releases {
		signature, err := s.sign(&releases[i])
		if err != nil || signature == "" {
			s.logger.Errorf("release service", "release %d was not signed: %v", releases[i].ID, err)
			skipped = append(skipped, releases[i].ID)
			continue
		}
		if err := s.repo.SetSignature(releases[i].ID, signature); err != nil {
			return signed, skipped, err
		}
		signed++
	}
	return signed, skipped, nil
}
