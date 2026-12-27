package main

import (
	"fmt"
	"os"

	"github.com/j-verb/aliasforge/internal/app"
	"github.com/j-verb/aliasforge/internal/store"
)

func main() {
	home, err := os.UserHomeDir()
	if err == nil {
		err = app.Run(store.Store{Home: home}, os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "aliasforge:", err)
		os.Exit(1)
	}
}
