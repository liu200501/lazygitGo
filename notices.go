// Package notices has the licenses of the work of others that lazygitGo
// contains. It is here because a file can only be embedded from its own folder.
package notices

import _ "embed"

// ThirdParty is THIRD_PARTY_NOTICES.md, which every copy of the app must carry.
//
//go:embed THIRD_PARTY_NOTICES.md
var ThirdParty string
