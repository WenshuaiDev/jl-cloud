package app

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

type cliOptions struct {
	configPath  string
	showVersion bool
}

func parseCLI(args []string, stdout, stderr io.Writer, build BuildInfo) (cliOptions, int, bool) {
	var options cliOptions
	program := programName(args)

	flags := flag.NewFlagSet(program, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&options.configPath, "config", "", "service configuration file")
	flags.BoolVar(&options.showVersion, "version", false, "print version and exit")

	var flagArgs []string
	if len(args) > 1 {
		flagArgs = args[1:]
	}
	if err := flags.Parse(flagArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options, exitSuccess, true
		}
		return options, exitConfigFailure, true
	}

	if options.showVersion {
		_, _ = fmt.Fprintf(stdout, "%s version=%s commit=%s\n", program, build.Version, build.GitCommit)
		return options, exitSuccess, true
	}
	if options.configPath == "" {
		_, _ = fmt.Fprintln(stderr, "missing required -config flag")
		return options, exitConfigFailure, true
	}
	return options, exitSuccess, false
}

func programName(args []string) string {
	if len(args) == 0 || args[0] == "" {
		return "service"
	}
	return args[0]
}
