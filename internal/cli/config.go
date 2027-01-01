package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	humane "github.com/sierrasoftworks/humane-errors-go"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// configFile is where the image looks if nobody names a file.
const configFile = "/etc/sleeve/sleeve.yaml"

// The settings. Each is a key of the file, and a variable: acoustid.share is
// $SLEEVE_ACOUSTID_SHARE.
const (
	keyLibrary      = "library"
	keyWork         = "work"
	keyBooks        = "books"
	keyData         = "data"
	keyListen       = "listen"
	keyWorkers      = "workers"
	keyOrigins      = "origins"
	keyUsers        = "users"
	keyIssuer       = "oidc.issuer"
	keyClientID     = "oidc.client_id"
	keyClientProof  = "oidc.client_secret"
	keyGroups       = "oidc.groups"
	keyAcoustID     = "acoustid.key"
	keyAcoustIDUser = "acoustid.user_key"
	keyShare        = "acoustid.share"
	keyJellyfin     = "jellyfin.url"
	keyJellyfinKey  = "jellyfin.key"
	keyJellyfinPath = "jellyfin.path"
	keyAudioMuse    = "audiomuse.url"
	keyListener     = "audiomuse.token"
	keyDetails      = "details"
	keyITunes       = "itunes"
	keySongIDs      = "song_ids"
	keyUserAgent    = "user_agent"
)

// keys are all settings, in the order in which `sleeve config` lists them.
var keys = []string{
	keyLibrary, keyBooks, keyWork, keyData, keyListen, keyWorkers, keyOrigins, keyUsers,
	keyIssuer, keyClientID, keyClientProof, keyGroups,
	keyAcoustID, keyAcoustIDUser, keyShare,
	keyJellyfin, keyJellyfinKey, keyJellyfinPath,
	keyAudioMuse, keyListener,
	keyDetails, keyITunes, keySongIDs, keyUserAgent,
}

// secrets only come from the environment, so that the file can go into a
// repository or a backup without a second thought.
var secrets = []string{keyClientProof, keyAcoustID, keyAcoustIDUser, keyJellyfinKey, keyListener}

func variable(key string) string {
	return "SLEEVE_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// config answers what a setting is: the flag, else the variable, else the file.
type config struct {
	v    *viper.Viper
	cmd  *cobra.Command
	path string // the file, or empty without one
}

// loadConfig reads the file that --config or $SLEEVE_CONFIG names. The default
// one may be missing.
func loadConfig(cmd *cobra.Command) (*config, error) {
	c := &config{v: viper.New(), cmd: cmd}
	for _, key := range keys {
		if err := c.v.BindEnv(key, variable(key)); err != nil {
			return nil, humane.Wrap(err, "can't read $"+variable(key), "This is a bug in sleeve. Please report it.")
		}
		if flag := cmd.Flags().Lookup(key); flag != nil {
			if err := c.v.BindPFlag(key, flag); err != nil {
				return nil, humane.Wrap(err, "can't read --"+key, "This is a bug in sleeve. Please report it.")
			}
		}
	}
	path, named := os.Getenv("SLEEVE_CONFIG"), true
	if flag := cmd.Flags().Lookup("config"); flag != nil && flag.Changed {
		path = flag.Value.String()
	}
	if path == "" {
		path, named = configFile, false
	}
	info, err := os.Stat(path) //nolint:gosec // whoever starts sleeve picks the file
	if errors.Is(err, fs.ErrNotExist) && !named {
		return c, nil
	}
	if err != nil {
		return nil, humane.Wrap(err, "can't read the settings in "+path, "Check the path and that sleeve may read it.")
	}
	if info.IsDir() {
		return nil, humane.New(path+" is a folder", "Docker creates a folder when a file it should mount is missing. Remove the folder, write the file, and start again.")
	}
	c.path = path
	c.v.SetConfigFile(path)
	c.v.SetConfigType("yaml")
	if err := c.v.ReadInConfig(); err != nil {
		return nil, humane.Wrap(err, "can't read the settings in "+path, "It has to be YAML. Look at the line that the message names.")
	}
	return c, c.check()
}

// check refuses what the file can't mean, so that a typo doesn't stay unnoticed.
func (c *config) check() error {
	file := viper.New()
	file.SetConfigFile(c.path)
	file.SetConfigType("yaml")
	if err := file.ReadInConfig(); err != nil {
		return humane.Wrap(err, "can't read the settings in "+c.path, "Check that the file isn't being written.")
	}
	for _, key := range file.AllKeys() {
		if slices.Contains(secrets, key) {
			return humane.New(key+" doesn't belong into "+c.path, "Set $"+variable(key)+" instead, for example in .env. The file has no secrets, so you can keep it in a repository.")
		}
		if !slices.Contains(keys, key) {
			return humane.New(fmt.Sprintf("%s has a setting that sleeve doesn't know: %s", c.path, key), "Check the spelling. These exist: "+strings.Join(c.fileKeys(), ", ")+".")
		}
	}
	return nil
}

func (c *config) fileKeys() []string {
	return slices.DeleteFunc(slices.Clone(keys), func(k string) bool { return slices.Contains(secrets, k) })
}

// origin says where a setting comes from.
func (c *config) origin(key string) string {
	switch flag := c.cmd.Flags().Lookup(key); {
	case flag != nil && flag.Changed:
		return "--" + key
	case os.Getenv(variable(key)) != "":
		return "$" + variable(key)
	case c.v.InConfig(key):
		return c.path
	}
	return "default"
}

// overruled warns about lines of the file that do nothing.
func (c *config) overruled(log *slog.Logger) {
	for _, key := range keys {
		if from := c.origin(key); c.v.InConfig(key) && from != c.path {
			log.Warn("a setting in the file is overruled", slog.String("setting", key), slog.String("file", c.path), slog.String("by", from))
		}
	}
}

func (c *config) text(key string) string { return strings.TrimSpace(c.v.GetString(key)) }

// list takes a list, or one text with commas or spaces, as variables have it.
func (c *config) list(key string) []string {
	var out []string
	switch value := c.v.Get(key).(type) {
	case []any:
		for _, one := range value {
			out = append(out, strings.TrimSpace(fmt.Sprint(one)))
		}
	case string:
		out = strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
	}
	return out
}

func (c *config) yes(key string) (bool, error) {
	text := c.text(key)
	if text == "" {
		return false, nil
	}
	yes, err := strconv.ParseBool(text)
	if err != nil {
		return false, humane.New(fmt.Sprintf("%s is neither true nor false but %q", key, text), "Set it to true or false in "+c.origin(key)+", or leave it out.")
	}
	return yes, nil
}

func (c *config) workers() (int, error) {
	text := c.text(keyWorkers)
	if text == "" {
		return max(1, runtime.NumCPU()/2), nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, humane.New(fmt.Sprintf("%s has to be a number from 1 on, not %q", keyWorkers, text), "Change it in "+c.origin(keyWorkers)+", or leave it out.")
	}
	return n, nil
}

// shop returns the country of the iTunes store to ask, or nothing.
func (c *config) shop() (string, error) {
	country := strings.ToLower(strings.TrimSpace(c.text(keyITunes)))
	if country == "" || country == "false" {
		return "", nil
	}
	if len(country) != 2 || strings.Trim(country, "abcdefghijklmnopqrstuvwxyz") != "" {
		return "", humane.New(fmt.Sprintf("%s has to be a country of two letters, such as de, not %q", keyITunes, country), "Change it in "+c.origin(keyITunes)+", or leave it out.")
	}
	return country, nil
}

func newConfigCommand(version string) *cobra.Command {
	s := &settings{version: version}
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show the settings and where they come from",
		Long: `Lists every setting with its value and whether a flag, a variable or the
file decided it. Secrets are only listed as set or not set.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return showConfig(cmd) },
	}
	s.flags(cmd)
	cmd.Flags().String(keyListen, listenDefault, "address of the web page ($SLEEVE_LISTEN)")
	return cmd
}

func showConfig(cmd *cobra.Command) error {
	c, err := loadConfig(cmd)
	if err != nil {
		return err
	}
	for _, key := range []string{keyShare, keyDetails, keySongIDs} {
		if _, err := c.yes(key); err != nil {
			return err
		}
	}
	if _, err := c.workers(); err != nil {
		return err
	}
	if _, err := c.shop(); err != nil {
		return err
	}
	file := c.path
	if file == "" {
		file = "none"
	}
	out := cmd.OutOrStdout()
	if _, err := fmt.Fprintf(out, "Settings file: %s\n\n", file); err != nil {
		return humane.Wrap(err, "can't print the settings", "Check where the output goes.")
	}
	for _, key := range keys {
		value, from := c.text(key), c.origin(key)
		if list := c.list(key); len(list) > 0 && (key == keyOrigins || key == keyUsers || key == keyGroups) {
			value = strings.Join(list, ", ")
		}
		switch {
		case value == "":
			value, from = "not set", ""
		case slices.Contains(secrets, key):
			value = "set"
		}
		if _, err := fmt.Fprintln(out, strings.TrimRight(fmt.Sprintf("%-20s %-40s %s", key, value, from), " ")); err != nil {
			return humane.Wrap(err, "can't print the settings", "Check where the output goes.")
		}
	}
	return nil
}
