package services

// Developer signatures (Q8-13): a developer who registered an ed25519 public key signs the module.tar.gz of a
// release; suggest and accept refuse a release without a good signature. Without a key nothing changes.

import (
	"archive/tar"
	"compress/gzip"
	"crypto/ed25519"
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
	"github.com/gclkaze/evamodulerepositoryserver/pkg/utils"
)

// packageFile is the file of a module that the developer signs: the one the Wizard reads out of a release.
const packageFile = "module.tar.gz"

// The messages start with the code the answers carry.
var (
	ErrDeveloperSignatureRequired = errors.New("developer_signature_required: this developer has a signing key, so the release must be signed")
	ErrDeveloperSignatureInvalid  = errors.New("developer_signature_invalid: the developer signature does not match " + packageFile)
	ErrDeveloperKeyInvalid        = errors.New("developer_key_invalid: the public key must be the base64 of an ed25519 public key")
	ErrDeveloperKeyExists         = errors.New("developer_key_exists: a key is already registered, a platform admin replaces it")
)

// DeveloperMessage is what a developer signature covers: name is the module's repoName, sha the hex sha256
// of module.tar.gz. EMM builds the same bytes.
func DeveloperMessage(name, version, sha string) []byte {
	return []byte(strings.Join([]string{"eva-module-dev-v1", name, version, strings.ToLower(sha)}, "\n"))
}

func decodePublicKey(v string) (ed25519.PublicKey, error) {
	key, err := base64.StdEncoding.DecodeString(v)
	if err != nil || len(key) != ed25519.PublicKeySize {
		return nil, ErrDeveloperKeyInvalid
	}
	return key, nil
}

// SetDeveloperKey stores the public key of the developer of the account userID. Without replace (the developer's
// own call) only the first key is stored; replacing is the admin's call.
func (s *UserService) SetDeveloperKey(userID uint, publicKey string, replace bool) error {
	publicKey = strings.TrimSpace(publicKey)
	if _, err := decodePublicKey(publicKey); err != nil {
		return err
	}
	dev, err := s.repo.FindByUserAccountID(userID)
	if err != nil {
		return err
	}
	if dev == nil {
		return fmt.Errorf("user %d is not a developer: %w", userID, utils.ErrNotFound)
	}
	stored, err := s.repo.SetSigningKey(dev.ID, publicKey, replace)
	if err != nil {
		return err
	}
	if !stored && !replace {
		return ErrDeveloperKeyExists
	}
	return nil
}

// developerKey is the registered key of the developer who releases mod, nil when there is none. An organization's
// release is its creator's; a developer's module belongs to the account Owner.EntityID (Caller.CanManage).
func (s *ReleaseService) developerKey(mod *models.Module, creatorID uint) (ed25519.PublicKey, error) {
	var dev *models.Developer
	var err error
	if mod.Owner.IsOrganization() {
		dev, err = s.userService.FindByID(creatorID)
	} else {
		dev, err = s.userService.FindByAccountID(mod.Owner.EntityID)
	}
	if err != nil || dev == nil || dev.SigningPublicKey == "" {
		return nil, err
	}
	return decodePublicKey(dev.SigningPublicKey)
}

func verifyDeveloper(key ed25519.PublicKey, name, version, sha, signature string) error {
	sig, err := base64.StdEncoding.DecodeString(signature)
	if err != nil || !ed25519.Verify(key, DeveloperMessage(name, version, sha), sig) {
		return ErrDeveloperSignatureInvalid
	}
	return nil
}

// checkSuggestSignature checks the signature of a new release against the module.tar.gz of the working copy and
// answers the signature to store: "" for a developer without a key.
func (s *ReleaseService) checkSuggestSignature(creatorID uint, mod *models.Module, version, signature string) (string, error) {
	key, err := s.developerKey(mod, creatorID)
	if err != nil || key == nil {
		return "", err
	}
	if signature == "" {
		return "", ErrDeveloperSignatureRequired
	}
	modPath, err := s.moduleService.sourcePath(mod)
	if err != nil {
		return "", err
	}
	f, err := os.Open(filepath.Join(modPath, packageFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrDeveloperSignatureInvalid
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	sha, err := sha256Of(f)
	if err != nil {
		return "", err
	}
	return signature, verifyDeveloper(key, mod.RepoName, version, sha, signature)
}

// checkAcceptSignature checks the stored signature again, against the module.tar.gz inside the stored dist file
// (the one that is delivered).
func (s *ReleaseService) checkAcceptSignature(rel *models.ModuleRelease) error {
	mod, err := s.moduleService.GetModule(rel.ModuleID)
	if err != nil {
		return err
	}
	if mod == nil {
		return fmt.Errorf("couldn't find the module of release %d", rel.ID)
	}
	key, err := s.developerKey(mod, rel.CreatorID)
	if err != nil || key == nil {
		return err
	}
	if rel.DeveloperSignature == "" {
		return ErrDeveloperSignatureRequired
	}
	path, err := s.moduleService.ReleaseFile(mod, rel, s.defaultDistFilename)
	if err != nil {
		return fmt.Errorf("release %d: %w", rel.ID, ErrReleaseFileChanged)
	}
	sha, err := packageHash(path)
	if err != nil {
		return err
	}
	return verifyDeveloper(key, mod.RepoName, rel.Version, sha, rel.DeveloperSignature)
}

// packageHash is the sha256 of the module.tar.gz inside the dist file; a dist without one has no good signature.
func packageHash(dist string) (string, error) {
	f, err := os.Open(dist)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return "", ErrDeveloperSignatureInvalid
		}
		if err != nil {
			return "", err
		}
		if h.Name == packageFile && h.Typeflag == tar.TypeReg {
			return sha256Of(tr)
		}
	}
}

func sha256Of(r io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
