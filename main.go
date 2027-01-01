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
	name := flags.String("name", "", "configured character to log in as")
	host := flags.String("host", "", "server host in domain:port form")
	useTLS := flags.Bool("ssl", false, "connect using TLS")
	worldName := flags.String("world-name", "", "display name for a directly configured world")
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
		case "host", "ssl", "world-name":
			directSet = true
		}
	})
	loaded, selected, err := config.Resolve(config.Options{
		ConfigPath: *configPath, Selector: *selector, Name: *name, DirectSet: directSet,
		Host: *host, WorldName: *worldName, SSL: *useTLS,
	})
	if err != nil {
		fmt.Fprintln(stderr, "gomu: "+err.Error())
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	model := ui.New(ctx, loaded, *configPath, selected, *timeout)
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
  gomu --config worlds.json [--world NAME] [--name CHARACTER]
  gomu --host DOMAIN:PORT [--ssl] [--world-name NAME]
  gomu

With --config, --name selects a character from the world's characters array.
After connecting, gomu sends "connect NAME PASSWORD" as one line.

JSON configuration:
  A single world can be written directly at the top level:
    {"name":"My MUD","host":"mud.example.org:4000","ssl":false,
     "characters":[{"name":"Ada","password":"secret"}]}

  Multiple worlds use a worlds array:
    {"worlds":[
      {"name":"My MUD","host":"mud.example.org:4000",
       "characters":[{"name":"Ada","password":"secret"}]},
      {"name":"Secure MUSH","host":"mush.example.org:4201","ssl":true}
    ]}

Highlights can be set globally, on a world, or on a character:
  "highlights":[{"pattern":"Ada","whole_line":false,
                 "style":{"bold":true,"foreground":"pink"}}]
Use /reload to apply configuration changes without reconnecting.

Interactive commands:
  /connect HOST [--ssl]          /disconnect   /reconnect
  /reload                        /world [NAME]
  /clear                         /help         /quit

Flags:`)
	flags.PrintDefaults()
}
