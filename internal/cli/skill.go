package cli

import (
	"strings"

	"github.com/downstairs-dawgs/updawg/internal/skill"
	"github.com/spf13/cobra"
)

func (o *options) skill() *cobra.Command {
	var mode, outdir string
	var force, check bool
	c := command("skill", "Print, check or install the updawg agent skill", func(c *cobra.Command, _ []string) error {
		if (c.Flags().Changed("mode") && strings.TrimSpace(mode) == "") ||
			(c.Flags().Changed("outdir") && strings.TrimSpace(outdir) == "") {
			return usage("provide a skill mode or output directory")
		}
		if check {
			statuses, err := skill.Check(mode, outdir)
			if err != nil {
				return usage(err.Error())
			}
			return o.print(c, statuses)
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
	f.BoolVar(&check, "check", false, "Compare installed skills with this binary without writing files")
	c.MarkFlagsMutuallyExclusive("check", "force")
	c.MarkFlagsMutuallyExclusive("mode", "outdir")
	return c
}
