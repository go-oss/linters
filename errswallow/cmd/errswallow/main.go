package main

import (
	"github.com/go-oss/linters/errswallow"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(errswallow.Analyzer)
}
