package server

import (
	"fmt"
	"io"

	"github.com/gclkaze/evamodulerepositoryserver/internal/backend"
	"github.com/gclkaze/evamodulerepositoryserver/internal/config"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
)

// RunCommand runs a one-off command of the binary:
//
//	sign-releases               sign every accepted release with MODREPO_SIGNING_KEY
//	generate-signing-key <dir>  write a new key pair into <dir>; prints the paths only
func RunCommand(args []string, out io.Writer) error {
	switch {
	case args[0] == "generate-signing-key" && len(args) == 2:
		private, public, err := services.GenerateSigningKey(args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "written:\n  %s (the module server)\n  %s (the Wizard)\n", private, public)
		return nil
	case args[0] == "sign-releases" && len(args) == 1:
		config.Init()
		be := backend.NewEvaModuleRepositoryBackend()
		if err := be.Initialize(); err != nil {
			return err
		}
		signed, skipped, err := be.GetReleaseService().SignAcceptedReleases()
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "signed %d releases\n", signed)
		if len(skipped) > 0 {
			return fmt.Errorf("not signed, release ids: %v", skipped)
		}
		return nil
	}
	return fmt.Errorf("unknown command: use sign-releases or generate-signing-key <dir>")
}
