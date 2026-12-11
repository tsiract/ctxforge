// Package skills embeds Context Forge's versioned, repository-maintained skill.
package skills

import _ "embed"

//go:embed ctxforge-analyze/SKILL.md
var Analyze []byte
