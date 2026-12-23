package updawg

import "embed"

// Skill contains the same instructions used by agents in this checkout.
//
//go:embed .agents/skills/updawg/SKILL.md .agents/skills/updawg/agents/openai.yaml LICENSE
var Skill embed.FS
