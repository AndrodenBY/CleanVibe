//go:build windows

package main

import "fmt"

// version is set at build time: go build -ldflags "-X main.version=1.2.3"
var version = "dev"

func versionCmd(args []string) error {
	if len(args) != 0 {
		usage()
	}
	fmt.Println("cleanvibe " + version)
	return nil
}
