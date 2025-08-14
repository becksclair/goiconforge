package main

import (
	"os"

	"iconforge/internal/generator"
)

func main() {
	generator.Run(os.Args[1:])
}
