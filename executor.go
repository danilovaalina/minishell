package executor

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"syscall"

	"minishell/parser"
)

var ErrSignal = errors.New("interrupted by signal")

func RunPipeline(pipeline []parser.ParsedCommand) error {
	if len(pipeline) == 0 {
		return nil
	}
	if len(pipeline) == 1 {
		// Одна команда — просто Execute
		return executeCommand(pipeline[0].Args, pipeline[0].Redirects)
	}

	// Создаём цепочку процессов
	cmds := make([]*exec.Cmd, len(pipeline))
	var filesToClose []io.Closer

	for i, pc := range pipeline {
		args := pc.Args
		redir := pc.Redirects

		// Ищем команду в PATH
		path, err := exec.LookPath(args[0])
		if err != nil {
			return fmt.Errorf("command not found: %s", args[0])
		}

		cmd := exec.Command(path, args[1:]...)

		if i == 0 {
			// Первая команда: stdin из файла или терминала
			if redir.Stdin != "" {
				inFile, err := os.Open(redir.Stdin)
				if err != nil {
					for _, f := range filesToClose {
						f.Close()
					}
					return fmt.Errorf("open %s: %w", redir.Stdin, err)
				}
				cmd.Stdin = inFile
				filesToClose = append(filesToClose, inFile)
			} else {
				cmd.Stdin = os.Stdin
			}
		}
		// Для i > 0: stdin будет установлен через pipe ниже
		if i == len(pipeline)-1 {
			// Последняя команда: stdout в файл или терминал
			if redir.Stdout != "" {
				var outFile *os.File
				var err error
				if redir.StdoutAppend {
					outFile, err = os.OpenFile(redir.Stdout, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0644)
				} else {
					outFile, err = os.OpenFile(redir.Stdout, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
				}
				if err != nil {
					for _, f := range filesToClose {
						f.Close()
					}
					return fmt.Errorf("open %s: %w", redir.Stdout, err)
				}
				cmd.Stdout = outFile
				cmd.Stderr = outFile // или оставить os.Stderr — решай
				filesToClose = append(filesToClose, outFile)
			} else {
				cmd.Stdout = os.Stdout
				cmd.Stderr = os.Stderr
			}
		}

		cmds[i] = cmd

	}

	// Создаём pipe'ы между командами
	for i := 0; i < len(cmds)-1; i++ {
		pr, pw, err := os.Pipe()
		if err != nil {
			for _, f := range filesToClose {
				f.Close()
			}
			return fmt.Errorf("pipe: %w", err)
		}
		cmds[i].Stdout = pw
		cmds[i+1].Stdin = pr
	}

	// Запускаем все команды
	for _, cmd := range cmds {
		if err := cmd.Start(); err != nil {
			// Если не удалось запустить — убиваем уже запущенные
			for _, c := range cmds {
				if c.Process != nil {
					c.Process.Kill()
				}
			}
			for _, f := range filesToClose {
				f.Close()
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
						for _, f := range filesToClose {
							f.Close()
						}
						return ErrSignal
					}
				}
			}
		}
	}

	for _, f := range filesToClose {
		f.Close()
	}

	return nil
}

func Execute(tokens []string) error {
	args, redir, err := parser.ParseCommand(tokens)
	if err != nil {
		return err
	}
	return executeCommand(args, redir)
}

// executeCommand запускает внешнюю команду
func executeCommand(args []string, redir parser.Redirects) error {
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

// ExpandVariables заменяет $VAR на значения из окружения
// Поддерживает только $LETTERS_AND_DIGITS_AND_UNDERSCORE
func ExpandVariables(s string) string {
	// Регулярное выражение: $, за которым идёт хотя бы один допустимый символ
	re := regexp.MustCompile(`\$([a-zA-Z_][a-zA-Z0-9_]*)`)

	return re.ReplaceAllStringFunc(s, func(match string) string {
		varName := match[1:] // убираем $
		if value, ok := os.LookupEnv(varName); ok {
			return value
		}
		return "" // переменная не задана → пустая строка
	})
}
