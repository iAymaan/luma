//go:build !darwin

package main

import "fmt"

func spotlight(string) (probe, func(), error) {
	return nil, nil, fmt.Errorf("Spotlight requires macOS")
}
