package main

import (
	"github.com/go-oss/linters/capturewrite"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(capturewrite.Analyzer)
}
