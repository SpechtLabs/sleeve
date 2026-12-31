// Package cli builds the sleeve command tree. [NewCommand] builds the
// root command with every subcommand attached, and [Execute] runs it with
// styled help and errors and turns the outcome into an exit status.
//
// Add a subcommand by writing a constructor like newVersionCommand that takes
// what it needs as arguments, and attaching it in NewCommand. Commands return
// humane errors (github.com/sierrasoftworks/humane-errors-go), which carry
// advice on what to do next along with what went wrong.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"

	"charm.land/fang/v2"
	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
)

// NewCommand returns the sleeve root command with every subcommand
// attached, configured by opts. Each call builds a new command tree.
func NewCommand(opts ...Option) *cobra.Command {
	o := defaultOptions()
	for _, opt := range opts {
		opt(o)
	}

	cmd := &cobra.Command{
		Use:   "sleeve",
		Short: "Sorts music into your library",
		Long: `sleeve takes album folders, single files and piles of recovered music,
finds out what they are, and files them where Jellyfin reads them.
It never guesses: whatever isn't certain waits for you in the inbox.`,
		// The error handler prints errors, and a usage dump after every error
		// buries the message.
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.AddCommand(newVersionCommand(*o), newImportCommand(o.version), newScanCommand(o.version), newServeCommand(o.version), newConfigCommand(o.version))
	return cmd
}

// explain prints an error with its cause and what to do about it.
func explain(w io.Writer, styles fang.Styles, err error) {
	fang.DefaultErrorHandler(w, styles, err)
	var h humane.Error
	if !errors.As(err, &h) {
		return
	}
	if c := h.Cause(); c != nil {
		_, _ = fmt.Fprintf(w, "  Why: %s\n", c)
	}
	for _, a := range h.Advice() {
		_, _ = fmt.Fprintf(w, "  Try: %s\n", a)
	}
	_, _ = fmt.Fprintln(w)
}

// Execute runs cmd with args, styling help, usage and errors, and returns
// the process's exit status: 1 when the command failed, after printing why,
// and 0 otherwise. An interrupt or SIGTERM cancels the context the command
// runs with.
func Execute(ctx context.Context, cmd *cobra.Command, args []string) int {
	cmd.SetArgs(args)

	// `sleeve version` is the single source of version information, so
	// fang's --version flag is off.
	err := fang.Execute(ctx, cmd,
		fang.WithoutVersion(),
		fang.WithErrorHandler(explain),
		fang.WithNotifySignal(os.Interrupt, syscall.SIGTERM),
	)
	if err != nil {
		return 1
	}
	return 0
}
