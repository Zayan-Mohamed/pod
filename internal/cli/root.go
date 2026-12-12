// Package cli wires POD's commands. It parses input and renders output; the
// work itself happens in internal/discovery.
package cli

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/Zayan-Mohamed/pod/internal/discovery"
	"github.com/Zayan-Mohamed/pod/internal/output"
	"github.com/Zayan-Mohamed/pod/internal/platform"
	"github.com/Zayan-Mohamed/pod/internal/version"
)

// InspectorFactory creates the platform inspector. Commands call it lazily so
// that commands which need no inspection (version) work on every platform.
type InspectorFactory func() (platform.Inspector, error)

// NewRootCommand builds the pod command tree.
func NewRootCommand(newInspector InspectorFactory) *cobra.Command {
	root := &cobra.Command{
		Use:           "pod",
		Short:         "POD - Process Orphan Detector",
		Long:          "POD finds development processes and the ports they hold, and explains how they relate.\nAll commands are read-only.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newScanCommand(newInspector), newInspectCommand(newInspector), newVersionCommand())
	return root
}

func newScanCommand(newInspector InspectorFactory) *cobra.Command {
	var verbose, asJSON, here bool
	var projectDir string
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "List processes with listening TCP ports, grouped by project",
		Long: "Scan lists every accessible process that holds a listening TCP port, grouped by the\n" +
			"project that contains its working directory. It never modifies any process.\n\n" +
			"With --here or --project, only processes whose working directory is inside that\n" +
			"project (including nested projects) are listed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var opts discovery.ScanOptions
			if here || cmd.Flags().Changed("project") {
				dir := projectDir
				switch {
				case here:
					wd, err := os.Getwd()
					if err != nil {
						return fmt.Errorf("determine current directory: %w", err)
					}
					dir = wd
				case dir == "":
					return errors.New("--project needs a directory")
				}
				scope, err := discovery.ResolveScope(dir)
				if err != nil {
					return err
				}
				opts.Scope = scope
			}
			insp, err := newInspector()
			if err != nil {
				return err
			}
			r, err := discovery.Scan(cmd.Context(), insp, opts)
			if err != nil {
				return fmt.Errorf("scan: %w", err)
			}
			if asJSON {
				return output.ScanJSON(cmd.OutOrStdout(), r)
			}
			return output.Scan(cmd.OutOrStdout(), r, verbose, time.Now())
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show command, working directory, sockets and ancestry")
	cmd.Flags().BoolVar(&asJSON, "json", false, "write machine-readable JSON (includes all details)")
	cmd.Flags().BoolVar(&here, "here", false, "only the project containing the current directory")
	cmd.Flags().StringVar(&projectDir, "project", "", "only the project containing `dir`")
	cmd.MarkFlagsMutuallyExclusive("verbose", "json")
	cmd.MarkFlagsMutuallyExclusive("here", "project")
	return cmd
}

func newInspectCommand(newInspector InspectorFactory) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "inspect <pid>",
		Short: "Show everything POD can observe about one process",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pid, err := parsePID(args[0])
			if err != nil {
				return err
			}
			insp, err := newInspector()
			if err != nil {
				return err
			}
			r, err := discovery.Inspect(cmd.Context(), insp, pid)
			if err != nil {
				return err
			}
			if asJSON {
				return output.InspectJSON(cmd.OutOrStdout(), r)
			}
			return output.Inspect(cmd.OutOrStdout(), r, time.Now())
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "write machine-readable JSON")
	return cmd
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version and build information",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "pod %s\ncommit: %s\nbuilt: %s\ngo: %s %s/%s\n",
				version.Version, version.Commit, version.Date, runtime.Version(), runtime.GOOS, runtime.GOARCH)
			return err
		},
	}
}

// parsePID validates a user-supplied PID.
func parsePID(s string) (int, error) {
	pid, err := strconv.Atoi(s)
	if err != nil || pid <= 0 || pid > math.MaxInt32 {
		return 0, fmt.Errorf("invalid PID %q: must be a positive integer", s)
	}
	return pid, nil
}
