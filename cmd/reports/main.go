package main

import (
	"context"
	"fmt"
	"os"
	"vishbuild/internal/reportcli"
)

func main() {
	if err := reportcli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
