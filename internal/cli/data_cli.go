package cli

import (
	"fmt"
	"os"

	"github.com/yetone/magpie/internal/appdir"
)

// unreachableStop ends magpie when its folders were moved to a disk that
// isn't connected, saying so in a box for the app, which has no terminal.
// magpie data still answers, to say where they are.
func unreachableStop(args []string) {
	err := appdir.Unreachable()
	if err == nil || len(args) > 0 && args[0] == "data" {
		return
	}
	fmt.Fprintln(os.Stderr, "magpie:", err)
	if hasGUI && (len(args) == 0 || servesPages(args) && args[0] != "serve" && args[0] != "tui" && args[0] != "web") {
		alert("magpie", err.Error())
	}
	os.Exit(1)
}
