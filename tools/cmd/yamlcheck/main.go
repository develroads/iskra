// yamlcheck parses each YAML file named and fails on the first that does not
// parse: the syntax check of the files actionlint does not read (dependabot.yml,
// moon's configuration).
//
//	go run ./cmd/yamlcheck file.yml ...
package main

import (
	"fmt"
	"os"

	"go.yaml.in/yaml/v4"
)

func main() {
	status := 0
	for _, f := range os.Args[1:] {
		b, err := os.ReadFile(f)
		if err == nil {
			var v any
			err = yaml.Unmarshal(b, &v)
			if err == nil && v == nil {
				err = fmt.Errorf("empty")
			}
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "yamlcheck: %s: %v\n", f, err)
			status = 1
			continue
		}
		fmt.Println("yaml ok:", f)
	}
	os.Exit(status)
}
