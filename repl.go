package repl

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"minishell/bultins"
	"minishell/executor"
	"minishell/parser"
)

const prompt = "minishell> "

func Run() error {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGQUIT)

	// Горутина, которая "съедает" сигналы — предотвращает завершение
	go func() {
		for {
			<-sigChan
			// Просто игнорируем — дочерние процессы получат сигнал от терминала сами
			// Мы только предотвращаем завершение minishell
		}
	}()

	scanner := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print(prompt)
		if !scanner.Scan() {
			// EOF (Ctrl+D)
			fmt.Println()
			return nil
		}

		line := scanner.Text()
		if strings.Contains(line, "|") {
			pipeline, err := parser.ParsePipeline(line)
			if err != nil {
				fmt.Fprintf(os.Stderr, "minishell: parse error: %v\n", err)
				continue
			}

			if len(pipeline) == 0 {
				continue
			}

			if err = executor.RunPipeline(pipeline); err != nil {
				if errors.Is(err, executor.ErrSignal) {
					fmt.Println()
				} else {
					fmt.Fprintf(os.Stderr, "minishell: %v\n", err)
				}
			}
			continue
		}

		args := strings.Fields(line)
		if len(args) == 0 {
			continue
		}

		cmd := args[0]
		// Проверяем, встроенная ли команда
		if fn, ok := bultins.Builtins[cmd]; ok {
			if err := fn(args[1:]); err != nil {
				if errors.Is(err, bultins.ErrExit) {
					return nil // штатный выход - не ошибка
				}
				return fmt.Errorf("builtin %s failed: %w", cmd, err)
			}
			continue
		}

		// Иначе внешняя команда
		if err := executor.Execute(args); err != nil {
			if errors.Is(err, executor.ErrSignal) {
				fmt.Println()
			} else {
				fmt.Fprint(os.Stderr, err)
			}
		}

	}
}
