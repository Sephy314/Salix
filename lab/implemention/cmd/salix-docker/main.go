package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "salix-docker:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("expected command: keygen, node, e2e, status, or healthcheck")
	}
	switch args[0] {
	case "keygen":
		return runKeygen(args[1:])
	case "node":
		return runNode(args[1:])
	case "e2e":
		return runE2E(args[1:])
	case "status":
		return runStatus(args[1:])
	case "healthcheck":
		return runHealthcheck(args[1:])
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func flagSet(name string) *flag.FlagSet {
	set := flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(os.Stderr)
	return set
}
