package step

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"bitbucket.org/gildas_cherruel/bb/cmd/common"
	plcommon "bitbucket.org/gildas_cherruel/bb/cmd/pipeline/common"
	"bitbucket.org/gildas_cherruel/bb/cmd/profile"
	"github.com/gildas/go-errors"
	"github.com/gildas/go-flags"
	"github.com/gildas/go-logger"
	"github.com/spf13/cobra"
)

var logCmd = &cobra.Command{
	Use:               "logs [flags] <pipeline-step-uuid-or-name>",
	Aliases:           []string{"log"},
	Short:             "display the logs of a pipeline step",
	Args:              cobra.RangeArgs(0, 1),
	ValidArgsFunction: logValidArgs,
	RunE:              logProcess,
}

var logOptions struct {
	Repository string
	PipelineID *flags.EnumFlag
	All        bool
	Dest       string
}

func init() {
	Command.AddCommand(logCmd)

	logOptions.PipelineID = flags.NewEnumFlagWithFunc("", plcommon.GetPipelineIDs)
	logCmd.Flags().StringVar(&logOptions.Repository, "repository", "", "Repository to get pipeline from. Defaults to the current repository")
	logCmd.Flags().Var(logOptions.PipelineID, "pipeline", "Pipeline to list steps from")
	logCmd.Flags().BoolVar(&logOptions.All, "all", false, "Download logs for all steps in the pipeline")
	logCmd.Flags().StringVar(&logOptions.Dest, "dest", "", "Directory to save log files to (one file per step)")
	_ = logCmd.MarkFlagRequired("pipeline")
	_ = logCmd.RegisterFlagCompletionFunc(logOptions.PipelineID.CompletionFunc("pipeline"))
}

func logValidArgs(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) != 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}

	if profile.Current == nil {
		return []string{}, cobra.ShellCompDirectiveNoFileComp
	}

	completions, err := GetPipelineStepCompletions(cmd.Context(), cmd, logOptions.PipelineID.Value)
	if err != nil {
		cobra.CompErrorln(err.Error())
		return []string{}, cobra.ShellCompDirectiveError
	}
	return common.FilterValidArgs(completions, args, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func logProcess(cmd *cobra.Command, args []string) error {
	log := logger.Must(logger.FromContext(cmd.Context())).Child(cmd.Parent().Name(), "getlogs")

	if logOptions.All {
		return logAllSteps(cmd, log)
	}

	if len(args) == 0 {
		return errors.Errorf("requires a step UUID or name argument (or use --all)")
	}

	stepUUID, err := resolveStepUUID(cmd, logOptions.PipelineID.Value, args[0])
	if err != nil {
		return err
	}

	prof, err := profile.GetProfileFromCommand(cmd.Context(), cmd)
	if err != nil {
		return err
	}

	steplog, err := prof.GetRaw(
		log.ToContext(cmd.Context()),
		cmd,
		fmt.Sprintf("pipelines/%s/steps/%s/log", logOptions.PipelineID.Value, stepUUID),
	)
	if err != nil {
		return errors.Join(errors.Errorf("failed to get logs for step %s", args[0]), err)
	}

	if logOptions.Dest != "" {
		name := args[0]
		if err := writeLogToFile(logOptions.Dest, name, steplog); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Saved: %s\n", filepath.Join(logOptions.Dest, sanitizeFilename(name)+".log"))
		return nil
	}

	_, err = io.Copy(os.Stdout, steplog)
	return err
}

func logAllSteps(cmd *cobra.Command, log *logger.Logger) error {
	steps, err := profile.GetAll[Step](cmd.Context(), cmd, fmt.Sprintf("pipelines/%s/steps", logOptions.PipelineID.Value))
	if err != nil {
		return errors.Join(errors.Errorf("failed to list steps for pipeline %s", logOptions.PipelineID.Value), err)
	}

	if len(steps) == 0 {
		fmt.Fprintln(os.Stderr, "No steps found in pipeline", logOptions.PipelineID.Value)
		return nil
	}

	prof, err := profile.GetProfileFromCommand(cmd.Context(), cmd)
	if err != nil {
		return err
	}

	for _, s := range steps {
		steplog, err := prof.GetRaw(
			log.ToContext(cmd.Context()),
			cmd,
			fmt.Sprintf("pipelines/%s/steps/%s/log", logOptions.PipelineID.Value, s.ID.String()),
		)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to get logs for step %s (%s): %v\n", s.Name, s.ID.String(), err)
			continue
		}

		if logOptions.Dest != "" {
			name := s.Name
			if name == "" {
				name = s.ID.String()
			}
			if err := writeLogToFile(logOptions.Dest, name, steplog); err != nil {
				fmt.Fprintf(os.Stderr, "Warning: failed to write logs for step %s: %v\n", name, err)
				continue
			}
			fmt.Fprintf(os.Stderr, "Saved: %s\n", filepath.Join(logOptions.Dest, sanitizeFilename(name)+".log"))
		} else {
			fmt.Fprintf(os.Stdout, "=== Step: %s (%s) ===\n", s.Name, s.ID.String())
			if _, err := io.Copy(os.Stdout, steplog); err != nil {
				return err
			}
			fmt.Fprintln(os.Stdout)
		}
	}

	return nil
}

// resolveStepUUID resolves a step identifier (UUID or name) to its UUID string.
// If the identifier parses as a UUID, it is returned as-is.
// Otherwise, all steps are fetched and the first name match (case-insensitive) is returned.
func resolveStepUUID(cmd *cobra.Command, pipelineID, identifier string) (string, error) {
	if _, err := common.ParseUUID(identifier); err == nil {
		return identifier, nil
	}

	steps, err := profile.GetAll[Step](cmd.Context(), cmd, fmt.Sprintf("pipelines/%s/steps", pipelineID))
	if err != nil {
		return "", errors.Join(errors.Errorf("failed to list steps for pipeline %s", pipelineID), err)
	}

	for _, s := range steps {
		if strings.EqualFold(s.Name, identifier) {
			return s.ID.String(), nil
		}
	}

	available := make([]string, 0, len(steps))
	for _, s := range steps {
		available = append(available, fmt.Sprintf("  %s  %s", s.ID.String(), s.Name))
	}
	return "", errors.Errorf("step %q not found in pipeline %s. Available steps:\n%s", identifier, pipelineID, strings.Join(available, "\n"))
}

// sanitizeFilename creates a filesystem-safe filename from a step name.
func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
		" ", "-",
	)
	return replacer.Replace(name)
}

func writeLogToFile(destDir, stepName string, reader io.Reader) error {
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return errors.Join(errors.Errorf("failed to create directory %s", destDir), err)
	}

	filename := sanitizeFilename(stepName) + ".log"
	fpath := filepath.Join(destDir, filename)

	file, err := os.Create(fpath)
	if err != nil {
		return errors.Join(errors.Errorf("failed to create file %s", fpath), err)
	}
	defer file.Close()

	_, err = io.Copy(file, reader)
	return err
}
