// Command hmm helps find and insert the command-line flag you need
// without leaving the command line.
package main

import "os"

// version is the release version, set at build time with
// -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}
