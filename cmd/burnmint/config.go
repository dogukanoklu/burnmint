package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/dogukanoklu/burnmint/internal/settings"
)

// configArgs describes the arguments of the config command.
const configArgs = "[set NAME VALUE | unset NAME]"

// setting is a preference that the config command can change.
type setting struct {
	name string
	set  func(s *settings.Settings, value string) error // an empty value restores the default
	// show returns the value in effect and whether the user chose it.
	show func(s settings.Settings) (value string, saved bool)
	// example is the value that the hint on changing the setting names.
	example func(value string) string
}

var configurable = []setting{
	{"port",
		func(s *settings.Settings, value string) (err error) {
			s.Ports = nil
			if value != "" {
				s.Ports, err = settings.ParsePorts(value)
			}
			return err
		},
		func(s settings.Settings) (string, bool) {
			if len(s.Ports) == 0 {
				return settings.FormatPorts(settings.DefaultPorts), false
			}
			return settings.FormatPorts(s.Ports), true
		},
		func(value string) string { return value }},
	{"limits",
		func(s *settings.Settings, value string) error {
			switch strings.ToLower(value) {
			case "on":
				s.Limits = new(true)
			case "off":
				s.Limits = new(false)
			case "":
				s.Limits = nil
			default:
				return errors.New("must be on or off")
			}
			return nil
		},
		func(s settings.Settings) (string, bool) {
			if s.Limits == nil {
				return "off", false
			}
			if *s.Limits {
				return "on", true
			}
			return "off", true
		},
		func(value string) string {
			if value == "on" {
				return "off"
			}
			return "on"
		}},
}

func findSetting(name string) (setting, error) {
	var names []string
	for _, s := range configurable {
		if s.name == name {
			return s, nil
		}
		names = append(names, s.name)
	}
	return setting{}, fmt.Errorf("unknown setting %q (want %s)", name, strings.Join(names, " or "))
}

// checkConfigArgs validates the arguments behind "config".
func checkConfigArgs(args []string) error {
	if len(args) == 0 {
		return nil
	}
	if !(args[0] == "set" && len(args) == 3 || args[0] == "unset" && len(args) == 2) {
		return errors.New("usage: burnmint config " + configArgs)
	}
	s, err := findSetting(args[1])
	if err != nil {
		return err
	}
	if args[0] == "set" {
		if args[2] == "" {
			return fmt.Errorf("the value of %s is empty; use: burnmint config unset %s", s.name, s.name)
		}
		if err := s.set(&settings.Settings{}, args[2]); err != nil {
			return fmt.Errorf("%s %w", s.name, err)
		}
	}
	return nil
}

func (a *app) settingsPath() (string, error) {
	if a.settings != "" {
		return a.settings, nil
	}
	return settings.DefaultPath()
}

// repairHint adds to an error about damaged settings how to solve it.
func repairHint(err error) error {
	if !errors.Is(err, settings.ErrDamaged) {
		return err
	}
	return fmt.Errorf("%w\nCorrect the file, or reset it with: burnmint config unset port", err)
}

// configure changes a setting if requested, and shows all of them.
func (a *app) configure() error {
	path, err := a.settingsPath()
	if err != nil {
		return err
	}
	saved, err := settings.Load(path)
	if errors.Is(err, settings.ErrDamaged) && len(a.args) > 0 {
		// A change starts over, or the file could be repaired only by hand.
		backup := path + ".bak"
		if err := os.Rename(path, backup); err != nil {
			return fmt.Errorf("back up damaged settings: %w", err)
		}
		fmt.Fprintf(a.stderr, "burnmint: %v\nburnmint: starting over; the old file is now %s\n", err, backup)
	} else if err != nil {
		return repairHint(err)
	}
	if len(a.args) > 0 {
		s, err := findSetting(a.args[1])
		if err != nil {
			return err
		}
		value := ""
		if a.args[0] == "set" {
			value = a.args[2]
		}
		if err := s.set(&saved, value); err != nil {
			return err
		}
		if err := saved.Save(path); err != nil {
			return err
		}
	}
	for _, s := range configurable {
		value, chosen := s.show(saved)
		note := "  (default)"
		if chosen {
			note = ""
		}
		fmt.Fprintf(a.stdout, "%s = %s%s\n  Change:  burnmint config set %s %s\n", s.name, value, note, s.name, s.example(value))
		if chosen {
			fmt.Fprintf(a.stdout, "  Default: burnmint config unset %s\n", s.name)
		}
	}
	fmt.Fprintf(a.stdout, "\nSettings file: %s\n", path)
	return nil
}
