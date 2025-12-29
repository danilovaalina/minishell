package executor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

type Redirects struct {
	Stdin        string // файл для <
	Stdout       string // файл для >
	StdoutAppend bool   // если >>, а не >
}

var ErrSignal = errors.New("interrupted by signal")

func RunPipeline(pipeline [][]string) error {
	if len(pipeline) == 0 {
		return nil
	}
	if len(pipeline) == 1 {
		// Одна команда — просто Execute
		return Execute(pipeline[0])
	}

	// Создаём цепочку процессов
	cmds := make([]*exec.Cmd, len(pipeline))

	for i, args := range pipeline {
		// Ищем команду в PATH
		path, err := exec.LookPath(args[0])
		if err != nil {
			return fmt.Errorf("command not found: %s", args[0])
		}
		cmds[i] = exec.Command(path, args[1:]...)
	}

	// Создаём pipe'ы между командами
	for i := 0; i < len(cmds)-1; i++ {
		pr, pw, err := os.Pipe()
		if err != nil {
			return fmt.Errorf("pipe: %w", err)
		}
		cmds[i].Stdout = pw
		cmds[i+1].Stdin = pr
		// Закроем концы позже — после запуска всех команд
	}

	// Устанавливаем Stdin первой и Stdout последней
	cmds[0].Stdin = os.Stdin
	cmds[len(cmds)-1].Stdout = os.Stdout
	cmds[len(cmds)-1].Stderr = os.Stderr

	// Запускаем все команды
	for _, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			// Если не удалось запустить — убиваем уже запущенные
			for _, c := range cmds {
				if c.Process != nil {
					err = c.Process.Kill()
					if err != nil {
						return err
					}
				}
			}
			return fmt.Errorf("start: %w", err)
		}
	}

	// закрываем все концы pipe'ов в родителе
	// (иначе дочерние процессы не получат EOF)
	for i := 0; i < len(cmds)-1; i++ {
		// Закрываем write-end предыдущей команды
		if cmds[i].Stdout != nil {
			cmds[i].Stdout.(*os.File).Close()
		}
		// Закрываем read-end следующей команды
		if cmds[i+1].Stdin != nil {
			cmds[i+1].Stdin.(*os.File).Close()
		}
	}

	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			// Проверка на сигнал — как раньше
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
					if status.Signaled() {
						return ErrSignal
					}
				}
			}
		}
	}
	return nil
}

func Execute(tokens []string) error {
	args, redir, err := parseCommand(tokens)
	if err != nil {
		return err
	}
	return executeCommand(args, redir)
}

// executeCommand запускает внешнюю команду
func executeCommand(args []string, redir Redirects) error {
	if len(args) == 0 {
		return nil
	}

	// Ищем исполняемый файл в PATH
	path, err := exec.LookPath(args[0])
	if err != nil {
		return fmt.Errorf("%s: command not found", args[0])
	}

	// Создаём команду
	cmd := exec.Command(path, args[1:]...)
	// Обработка stdin
	if redir.Stdin != "" {
		inFile, err := os.Open(redir.Stdin)
		if err != nil {
			return fmt.Errorf("open %s: %w", redir.Stdin, err)
		}
		defer inFile.Close()
		cmd.Stdin = inFile
	} else {
		cmd.Stdin = os.Stdin
	}

	// Обработка stdout
	if redir.Stdout != "" {
		var outFile *os.File
		if redir.StdoutAppend {
			outFile, err = os.OpenFile(redir.Stdout, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
		} else {
			outFile, err = os.OpenFile(redir.Stdout, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
		}
		if err != nil {
			return fmt.Errorf("open %s: %w", redir.Stdout, err)
		}
		defer outFile.Close()
		cmd.Stdout = outFile
		cmd.Stderr = outFile
	} else {
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
	}

	// Запускаем и ждём завершения
	if err = cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok {
				if status.Signaled() {
					return ErrSignal
				}
			}
		}
		return err
	}
	return nil
}

// parseCommand parses a command line like: echo hello > out.txt
// Returns: args, redirects, error
func parseCommand(tokens []string) ([]string, Redirects, error) {
	var args []string
	var redir Redirects

	i := 0
	for i < len(tokens) {
		token := tokens[i]
		if token == ">" {
			if i+1 >= len(tokens) {
				return nil, redir, fmt.Errorf("syntax error: missing filename after >")
			}
			redir.Stdout = tokens[i+1]
			redir.StdoutAppend = false
			i += 2
		} else if token == ">>" {
			if i+1 >= len(tokens) {
				return nil, redir, fmt.Errorf("syntax error: missing filename after >>")
			}
			redir.Stdout = tokens[i+1]
			redir.StdoutAppend = true
			i += 2
		} else if token == "<" {
			if i+1 >= len(tokens) {
				return nil, redir, fmt.Errorf("syntax error: missing filename after <")
			}
			redir.Stdin = tokens[i+1]
			i += 2
		} else {
			args = append(args, token)
			i++
		}
	}

	// Проверка: команда должна быть непустой
	if len(args) == 0 {
		return nil, redir, fmt.Errorf("empty command")
	}

	return args, redir, nil
}
