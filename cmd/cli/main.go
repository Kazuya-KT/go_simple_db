package main

import (
	"bufio"
	"example.com/go_simple_db/internal/parser"
	"fmt"
	"os"
	"strings"
)

func main() {
	in := bufio.NewScanner(os.Stdin)

	fmt.Println("go_simple_db - type 'exit' to quit")
	for {
		fmt.Print("db> ")
		if !in.Scan() {
			break
		}
		line := strings.TrimSpace(in.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			break
		}
		stmt, err := parser.Parse(line)
		if err != nil {
			fmt.Println(err)
		}
		fmt.Printf("%#v\n", stmt)
	}
}
