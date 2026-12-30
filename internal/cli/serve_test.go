package cli

import (
	"strings"
	"testing"
)

func TestServeRefusesAnOddSetting(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SLEEVE_LIBRARY", root+"/Music")
	t.Setenv("SLEEVE_WORK", root+"/.sleeve")
	t.Setenv("SLEEVE_DATA", root+"/data")
	t.Setenv("SLEEVE_SONG_IDS", "perhaps")
	cmd := newServeCommand("test")
	cmd.SetArgs([]string{"--offline"})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.ExecuteContext(t.Context()); err == nil || !strings.Contains(err.Error(), "SLEEVE_SONG_IDS") {
		t.Errorf("error: %v", err)
	}
}
