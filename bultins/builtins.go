package bultins

import (
	"fmt"
	"os"
	"strings"
)

// BuiltinFunc — тип для встроенных команд
type BuiltinFunc func([]string) error

var Builtins = map[string]BuiltinFunc{
	"cd":   builtinCd,
	"pwd":  builtinPwd,
	"echo": builtinEcho,
	"exit": builtinExit,
}

func builtinPwd(_ []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("pwd: %w", err)
	}
	fmt.Println(dir)
	return nil
}

func builtinCd(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("cd: expected argument")
	}
	if err := os.Chdir(args[0]); err != nil {
		return fmt.Errorf("cd: %w", err)
	}
	return nil
}

func builtinEcho(args []string) error {
	fmt.Println(strings.Join(args, " "))
	return nil
}

func builtinExit(_ []string) error {
	return fmt.Errorf("exit command")
}

// ErrExit - маркер для выхода
var ErrExit = fmt.Errorf("exit command")
