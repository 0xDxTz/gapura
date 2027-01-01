// Command gapura is the panel, the node and the shim in one binary.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/0xDxTz/gapura/internal/brand"
	"github.com/0xDxTz/gapura/internal/node/shim"
	"github.com/0xDxTz/gapura/internal/version"
)

const usage = `Usage: gapura <command> [flags]

  serve                    run the panel and a node on this machine
  node                     run a node that connects to a panel elsewhere
  relay                    run a relay on a machine with a public address, for
                           nodes at home that players cannot reach
  relay add NAME           let a home use it, prints the code for the panel
  relay list, revoke NAME
  admin create             create an account
  admin reset-password     give an account a new password
  admin disable-2fa        turn off two-factor sign-in for an account
  stop-games               stop every game server while the panel does not run
  backup-db FILE           copy the panel's database, also while it runs
  report                   describe a problem for an issue, without names,
                           addresses or secrets; also when nothing runs
  version                  print the version

"gapura <command> --help" lists the flags. Every flag can also be set in the
environment: --public-url is GAPURA_PUBLIC_URL.
`

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	// The shim lives as long as its game; it gets nothing it does not need.
	if len(args) > 0 && args[0] == "shim" {
		return shim.Main(args[1:])
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if known, err := osCommand(args); known {
		return finish(err)
	}
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage+osUsage)
		return 2
	}
	var err error
	switch cmd, rest := args[0], args[1:]; cmd {
	case "serve":
		err = serve(rest)
	case "node":
		err = runNode(rest)
	case "relay":
		err = runRelay(rest)
	case "admin":
		err = admin(rest)
	case "stop-games":
		err = stopGames(rest)
	case "backup-db":
		err = backupDB(rest)
	case "report":
		err = writeReport(rest)
	case "version", "--version", "-v":
		fmt.Printf("%s %s (%s)\n", brand.Name, version.Version, version.Commit)
	case "help", "--help", "-h":
		fmt.Print(usage + osUsage)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q.\n\n%s", cmd, usage+osUsage)
		return 2
	}
	return finish(err)
}

// finish tells what went wrong and returns the exit code for it.
func finish(err error) int {
	var bad usageError
	switch {
	case errors.Is(err, flag.ErrHelp):
		return 0
	case errors.As(err, &bad):
		fmt.Fprintln(os.Stderr, "gapura:", err)
		return 2
	case err != nil:
		fmt.Fprintln(os.Stderr, "gapura:", err)
		return 1
	}
	return 0
}

type usageError string

func (e usageError) Error() string { return string(e) }

// flags is a flag set whose flags also read the environment.
type flags struct {
	*flag.FlagSet
	data string
}

func newFlags(name string) *flags {
	f := &flags{FlagSet: flag.NewFlagSet("gapura "+name, flag.ContinueOnError)}
	f.StringVar(&f.data, "data", defaultData(), "data `directory`")
	return f
}

// parse reads the environment, then args, and requires want positional arguments.
func (f *flags) parse(args []string, want int) error {
	var err error
	f.VisitAll(func(fl *flag.Flag) {
		key := strings.ToUpper(brand.Slug + "_" + strings.ReplaceAll(fl.Name, "-", "_"))
		if v, ok := os.LookupEnv(key); ok && err == nil {
			if e := f.Set(fl.Name, v); e != nil {
				err = usageError(fmt.Sprintf("%s=%q: %v", key, v, e))
			}
		}
	})
	if err != nil {
		return err
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return usageError("see " + f.Name() + " --help")
	}
	if f.NArg() != want {
		return usageError(fmt.Sprintf("%s takes %d argument(s) after its flags, got %q", f.Name(), want, f.Args()))
	}
	f.data, err = filepath.Abs(f.data)
	return err
}
