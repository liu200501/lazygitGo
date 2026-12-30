package repository

import "github.com/jesseduffield/lazygit/pkg/common"

// sessionCommon is what the library behind a session is configured with.
func sessionCommon() *common.Common {
	cmn := common.NewDummyCommon()
	// Without this, rewriting history is refused in a repository that signs
	// its commits, as the library would hand the terminal over for a
	// passphrase. There is no terminal here: Git signs through its agent or
	// an unencrypted key, as for a new commit, and reports it when it cannot.
	cmn.UserConfig().Git.OverrideGpg = true
	return cmn
}
