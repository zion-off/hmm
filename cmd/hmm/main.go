// Command hmm helps find and insert the command-line flag you need
// without leaving the command line.
package main

import "os"

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdout, os.Stderr)))
}
