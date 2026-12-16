// Package domain holds the shared value types that flow between hmm's
// core packages. It depends only on the standard library. Edge packages
// parse external spellings into these types once at their boundary, and
// render wire formats once at the output boundary; nothing in this
// package parses input or performs I/O.
package domain
