package main

import (
	"os"
	_ "os/signal"
	_ "syscall"

	"minishell/repl"
)

func main() {
	if err := repl.Run(); err != nil {
		os.Exit(1)
	}
}
