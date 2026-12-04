package main

import (
	"github.com/go-oss/linters/jsonmarshaller"
	"golang.org/x/tools/go/analysis/singlechecker"
)

func main() {
	singlechecker.Main(jsonmarshaller.Analyzer)
}
