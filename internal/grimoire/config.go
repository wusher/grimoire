package grimoire

import (
	"encoding/json"
	"fmt"
	"os"
)

type Config struct {
	Boring bool `json:"boring"`
	// HookReview is nil (on) unless set; off skips update hook review.
	HookReview *bool `json:"hookreview,omitempty"`
	// Autofetch, off by default, lets index and toc fetch a stale upstream (at most daily).
	Autofetch bool `json:"autofetch,omitempty"`
}

// ReviewHooks reports whether updates review active hooks; the default is on.
func (c Config) ReviewHooks() bool { return c.HookReview == nil || *c.HookReview }

func configuredOptions(paths Paths) (Config, error) {
	body, err := os.ReadFile(paths.ConfigFile())
	if os.IsNotExist(err) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var config Config
	if err := json.Unmarshal(body, &config); err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	return config, nil
}

func (c *CLI) configure(args []string) (int, error) {
	if len(args) == 0 {
		if c.configErr != nil {
			return 1, c.configErr
		}
		c.writeResponsive(c.Out, "", Grey, fmt.Sprintf("boring=%t", c.Config.Boring), Grey)
		return 0, nil
	}
	if (args[0] != "boring" && args[0] != "hookreview" && args[0] != "autofetch") || len(args) > 2 {
		return 1, fmt.Errorf("usage: grimoire config boring|hookreview|autofetch [true|false]")
	}
	value := true
	if len(args) == 2 {
		switch {
		case args[1] == "true":
			value = true
		case args[1] == "false":
			value = false
		case args[0] == "hookreview" && args[1] == "on":
			value = true
		case args[0] == "hookreview" && args[1] == "off":
			value = false
		default:
			return 1, fmt.Errorf("%s must be true or false", args[0])
		}
	}
	updated := c.Config
	switch args[0] {
	case "hookreview":
		updated.HookReview = &value
	case "autofetch":
		updated.Autofetch = value
	default:
		updated.Boring = value
	}
	unlock, err := lockBindings(c.Paths)
	if err != nil {
		return 1, err
	}
	defer unlock()
	if err := writeJSONFile(c.Paths.ConfigFile(), updated); err != nil {
		return 1, fmt.Errorf("save config: %w", err)
	}
	c.Config = updated
	c.configErr = nil
	c.writeResponsive(c.Out, "", Grey, fmt.Sprintf("%s=%t", args[0], value), Grey)
	c.writePathChange(c.Out, PathChange{Action: "updated config", Path: c.Paths.ConfigFile()})
	return 0, nil
}
