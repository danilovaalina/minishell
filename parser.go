package parser

import (
	"fmt"
	"strings"

	"minishell/executor"
)

type Redirects struct {
	Stdin        string // файл для <
	Stdout       string // файл для >
	StdoutAppend bool   // если >>, а не >
}

type ParsedCommand struct {
	Args      []string
	Redirects Redirects
}

// ParsePipeline разбивает строку на список команд, разделённых |
// Каждая команда — это []string аргументов
func ParsePipeline(line string) ([]ParsedCommand, error) {
	parts := strings.Split(line, "|")
	var pipeline []ParsedCommand

	for i, part := range parts {
		tokens := strings.Fields(strings.TrimSpace(part))
		if len(tokens) == 0 {
			continue
		}

		args, redir, err := ParseCommand(tokens)
		if err != nil {
			return nil, fmt.Errorf("command %d: %w", i+1, err)
		}

		// Валидация: < только в первой, > >> только в последней
		if i > 0 && redir.Stdin != "" {
			return nil, fmt.Errorf("redirect '<' not allowed after first command in pipeline")
		}
		if i < len(parts)-1 && (redir.Stdout != "" || redir.StdoutAppend) {
			return nil, fmt.Errorf("redirect '>' or '>>' not allowed before last command in pipeline")
		}

		pipeline = append(pipeline, ParsedCommand{
			Args:      args,
			Redirects: redir,
		})
	}

	if len(pipeline) == 0 {
		return nil, fmt.Errorf("empty pipeline")
	}
	return pipeline, nil
}

// ParseCommand parses a command line like: echo hello > out.txt
// Returns: args, redirects, error
func ParseCommand(tokens []string) ([]string, Redirects, error) {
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

	// Подстановка переменных в аргументах
	var expandedArgs []string
	for _, arg := range args {
		expandedArgs = append(expandedArgs, executor.ExpandVariables(arg))
	}

	return expandedArgs, redir, nil
}
