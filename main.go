package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gomu/internal/config"
	"gomu/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(arguments []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gomu", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "path to a JSON world configuration file")
	selector := flags.String("world", "", "name of the world to select from the config file")
	domain := flags.String("domain", "", "server hostname or IP address")
	port := flags.Int("port", config.DefaultPort, "server TCP port")
	useTLS := flags.Bool("ssl", false, "connect using TLS")
	worldName := flags.String("world-name", "", "display name for a directly configured world")
	character := flags.String("character", "", "character name, or configured character to select with --config")
	password := flags.String("password", "", "character password")
	autoLogin := flags.Bool("auto-login", false, "send the configured character name and password after connecting")
	timeout := flags.Duration("timeout", 15*time.Second, "connection timeout")
	showVersion := flags.Bool("version", false, "print version and exit")
	flags.Usage = func() { printUsage(stderr, flags) }

	if err := flags.Parse(arguments); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "gomu: unexpected arguments: %v\n", flags.Args())
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, "gomu "+version)
		return 0
	}
	if *timeout <= 0 {
		fmt.Fprintln(stderr, "gomu: --timeout must be greater than zero")
		return 2
	}

	directSet := false
	flags.Visit(func(current *flag.Flag) {
		switch current.Name {
		case "domain", "port", "ssl", "world-name", "password", "auto-login":
			directSet = true
		case "character":
			directSet = *configPath == ""
		}
	})
	worlds, selected, err := config.Resolve(config.Options{
		ConfigPath: *configPath, Selector: *selector, DirectSet: directSet,
		Domain: *domain, WorldName: *worldName, Port: *port, SSL: *useTLS,
		Character: *character, Password: *password, AutoLogin: *autoLogin,
	})
	if err != nil {
		fmt.Fprintln(stderr, "gomu: "+err.Error())
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	model := ui.New(ctx, worlds, selected, *timeout)
	defer model.Close()
	program := tea.NewProgram(model, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(stderr, "gomu: "+err.Error())
		return 1
	}
	return 0
}

func printUsage(writer io.Writer, flags *flag.FlagSet) {
	fmt.Fprintln(writer, `gomu - a terminal client for MUCK, MUSH, MUD, and other MU* servers

Usage:
  gomu --config worlds.json [--world NAME] [--character NAME]
  gomu --domain HOST [--port PORT] [--ssl] [character options]
  gomu

Character options:
  --character NAME --password PASSWORD [--auto-login]

With --config, --character selects a character from the world's characters
array. A single configured character is selected automatically.

Auto-login sends the selected character name and password as two lines
immediately after connecting. If several characters are available, select
one with --character or /character. Without auto-login, no credentials are
sent automatically.

JSON configuration:
  A single world can be written directly at the top level:
    {"name":"My MUD","domain":"mud.example.org","port":4000,"ssl":false,
     "character":{"name":"Ada","password":"secret"},"auto_login":true}

  Multiple worlds and characters use worlds and characters arrays:
    {"worlds":[
      {"name":"My MUD","domain":"mud.example.org","port":4000,
       "characters":[
         {"name":"Ada","password":"secret"},
         {"name":"Grace","password":"another-secret"}
       ],"auto_login":true},
      {"name":"Secure MUSH","domain":"mush.example.org","port":4201,"ssl":true}
    ]}

Interactive commands:
  /connect HOST [PORT] [--ssl]   /disconnect   /reconnect
  /world [NAME]                  /character [NAME]
  /clear                         /help         /quit

Flags:`)
	flags.PrintDefaults()
}
