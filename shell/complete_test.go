package shell

import (
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestCompletionListIsLimited(t *testing.T) {
	list := completionList(strings.Fields(strings.Repeat("name ", maxCompletionNames+5)))
	assert.Contains(t, list, "... and 5 more")
}
