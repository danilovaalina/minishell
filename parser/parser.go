package parser

import (
	"strings"
)

// ParsePipeline разбивает строку на список команд, разделённых |
// Каждая команда — это []string аргументов
func ParsePipeline(line string) [][]string {
	parts := strings.Split(line, "|")
	var pipeline [][]string
	for _, part := range parts {
		// Убираем пробелы по краям и разбиваем на аргументы
		args := strings.Fields(strings.TrimSpace(part))
		if len(args) == 0 {
			continue // пропускаем пустые части (например, `cmd | | cmd2`)
		}
		pipeline = append(pipeline, args)
	}
	return pipeline
}
