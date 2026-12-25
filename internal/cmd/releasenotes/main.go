// The releasenotes command reads commit subjects from standard input, one per
// line, and prints the release notes. The release workflow uses it.
package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/releasenotes"
)

func main() {
	input, err := io.ReadAll(os.Stdin)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(releasenotes.FromCommits(strings.Split(string(input), "\n")).Markdown())
}
