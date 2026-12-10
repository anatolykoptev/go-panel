// Command gen prints CAPABILITIES.md from capabilities.Features:
//
//	go run ./capabilities/cmd/gen > CAPABILITIES.md
package main

import (
	"fmt"

	"github.com/anatolykoptev/go-panel/capabilities"
)

func main() { fmt.Print(capabilities.Markdown()) }
