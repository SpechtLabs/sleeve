package cli

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"

	"github.com/spechtlabs/sleeve/internal/engine"
	"github.com/spechtlabs/sleeve/internal/store"
)

func newImportCommand(version string) *cobra.Command {
	s := &settings{version: version}
	cmd := &cobra.Command{
		Use:   "import [folder or file]...",
		Short: "Sort music into the library",
		Long: `Copies the music, identifies it, and files it in the library.
The source is only read. Whatever isn't certain waits in the inbox.

An import that was interrupted continues first. Without a folder, that's all
it does.`,
		RunE: func(cmd *cobra.Command, args []string) error { return runImport(cmd, s, args) },
	}
	s.flags(cmd)
	return cmd
}

func runImport(cmd *cobra.Command, s *settings, args []string) error {
	ctx := cmd.Context()
	for _, a := range args {
		if _, err := os.Stat(a); err != nil {
			return humane.Wrap(err, "can't read "+a, "Check the path.")
		}
	}
	e, done, err := s.open(cmd, slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)))
	if err != nil {
		return err
	}
	defer done()
	if err := e.Recover(ctx); err != nil {
		return humane.Wrap(err, "can't finish the last run", "Look at the message above; nothing was deleted.")
	}
	events, stop := e.Events.Listen()
	defer stop()
	go progress(events, cmd.ErrOrStderr())
	left, err := e.Interrupted(ctx)
	if err != nil {
		return humane.Wrap(err, "can't read the database", "Check the data folder.")
	}
	for _, d := range left {
		if err := e.Process(ctx, d); err != nil {
			return humane.Wrap(err, "the import stopped", "Run the same command again.")
		}
		if err := report(cmd, e, d); err != nil {
			return err
		}
	}
	for _, a := range args {
		d, err := e.Import(ctx, a)
		if err != nil {
			return humane.Wrap(err, "can't copy "+a, "Check the free space on the library's disk.")
		}
		if err := e.Process(ctx, d); err != nil {
			return humane.Wrap(err, "the import stopped", "Run the same command again.")
		}
		if err := report(cmd, e, d); err != nil {
			return err
		}
	}
	return nil
}

// progress prints a line for every ten percent of a step.
func progress(events <-chan engine.Event, w io.Writer) {
	last := ""
	for ev := range events {
		if ev.Kind != "step" || ev.Total == 0 {
			continue
		}
		if line := fmt.Sprintf("%s %d%%", ev.Step, 10*ev.Done/ev.Total*10); line != last {
			last = line
			_, _ = fmt.Fprintln(w, line)
		}
	}
}

// report prints what became of a drop.
func report(cmd *cobra.Command, e *engine.Engine, d *store.Drop) error {
	if d.State == store.DropFailed {
		return humane.New(d.Message, "Nothing was lost: the files are still in the work folder.")
	}
	count, err := e.DB.CountFiles(cmd.Context(), d.ID)
	if err != nil {
		return humane.Wrap(err, "can't read the result", "Look at the library; the import itself is done.")
	}
	others := 0
	for _, n := range d.Others {
		others += n
	}
	parts := []string{}
	for state, words := range map[string]string{store.FileShelved: "in the library", store.FileKnown: "already there", store.FileBook: "in the audiobooks", store.FileAttic: "in the attic", store.FileAsked: "waiting in the inbox"} {
		if n := count[state]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, words))
		}
	}
	slices.Sort(parts)
	if others > 0 {
		parts = append(parts, fmt.Sprintf("%d other files", others))
	}
	_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", d.Name, strings.Join(parts, ", "))
	return err
}

func newScanCommand(version string) *cobra.Command {
	s := &settings{version: version}
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Read the library again",
		Long:  "Reads every file in the library and rebuilds sleeve's index from the tags. Run it after you changed files by hand.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			e, done, err := s.open(cmd, slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)))
			if err != nil {
				return err
			}
			defer done()
			n, err := e.Scan(cmd.Context(), func(int, int) {})
			if err != nil {
				return humane.Wrap(err, "can't read the library", "Check the folder and its permissions.")
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%d songs\n", n)
			return err
		},
	}
	s.flags(cmd)
	return cmd
}
