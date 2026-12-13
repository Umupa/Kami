// Kami is a menu bar app: a panel that hands the text at hand to a model
// and renders the answer as Markdown. Run with a subcommand, the same
// executable is its command line.
package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	"github.com/egoist/mygo"

	"github.com/Umupa/Kami/internal/app"
	"github.com/Umupa/Kami/internal/cli"
)

//go:embed mygo.json
var manifest []byte

func version() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	// Plain go builds have no app bundle or MyGo linker metadata.
	var info struct{ Version string }
	if json.Unmarshal(manifest, &info) != nil || info.Version == "" {
		return "dev"
	}
	return info.Version
}

func main() {
	if args := cli.CommandArgs(os.Args[1:]); len(args) > 0 {
		if args[0] == "check" {
			app.ConfigureNetwork()
		}
		os.Exit(cli.Run(&cli.Env{
			Version:  version(),
			UserData: func() (string, error) { return mygo.App.Path(mygo.PathUserData) },
			Stdin:    os.Stdin,
			Stdout:   os.Stdout,
			Stderr:   os.Stderr,
		}, args))
	}
	app.ConfigureNetwork()
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
