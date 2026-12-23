package cli

import (
	"strings"

	"github.com/downstairs-dawgs/updawg/internal/skill"
	"github.com/spf13/cobra"
)

func (o *options) skill() *cobra.Command {
	var mode, outdir string
	var force bool
	c := command("skill", "Print or install the updawg agent skill", func(c *cobra.Command, _ []string) error {
		if (c.Flags().Changed("mode") && strings.TrimSpace(mode) == "") ||
			(c.Flags().Changed("outdir") && strings.TrimSpace(outdir) == "") {
			return usage("provide a skill mode or output directory")
		}
		if mode == "" && outdir == "" {
			if force {
				return usage("--force requires --mode or --outdir")
			}
			data, err := skill.Markdown()
			if err != nil {
				return err
			}
			_, err = c.OutOrStdout().Write(data)
			return err
		}
		dir, err := skill.Destination(mode, outdir)
		if err != nil {
			return usage(err.Error())
		}
		receipt, err := skill.Install(dir, force)
		if err != nil {
			return err
		}
		return o.print(c, receipt)
	})
	f := c.Flags()
	f.StringVarP(&mode, "mode", "m", "", "antigravity, gemini, universal, claude, codex or github (optional -global or -project suffix, github defaults to project)")
	f.StringVarP(&outdir, "outdir", "o", "", "Exact destination directory for SKILL.md and metadata")
	f.BoolVarP(&force, "force", "f", false, "Replace existing bundle files")
	c.MarkFlagsMutuallyExclusive("mode", "outdir")
	return c
}
