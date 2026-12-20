package shell

import (
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestWords(t *testing.T) {
	for _, test := range []struct {
		line  string
		words []string
		quote rune
		ok    bool
	}{
		{"", []string{""}, 0, true},
		{"ls\u2003", []string{"ls", ""}, 0, true},
		{`run '' ""`, []string{"run", "", ""}, 0, true},
		{`run x\ x`, []string{"run", "x x"}, 0, true},
		{`run a'b c'd`, []string{"run", "ab cd"}, 0, true},
		{`run "a\"b`, []string{"run", `a"b`}, '"', true},
		{`run 'a"b`, []string{"run", `a"b`}, '\'', true},
		{`run "x\`, []string{"run", `x\`}, '"', false},
		{`run 'x\`, []string{"run", `x\`}, '\'', false},
		{`run x\\`, []string{"run", `x\\`}, 0, false},
	} {
		words, quote, ok := Words(test.line)
		assert.Equal(t, test.words, words, test.line)
		assert.Equal(t, test.quote, quote, test.line)
		assert.Equal(t, test.ok, ok, test.line)
	}
}

func TestQuotedCompletion(t *testing.T) {
	for _, line := range []string{"run ", `run "`, "run '"} {
		_, quote, ok := Words(line)
		assert.True(t, ok)
		insert, names := Choices(`my "game"`)("", quote)
		assert.Nil(t, names)
		args, err := Split(line + insert)
		assert.NoError(t, err)
		assert.Equal(t, []string{"run", `my "game"`}, args)
	}

	insert, names := Choices("can't")("can", '\'')
	assert.Empty(t, insert)
	assert.Nil(t, names)
}

func TestCompletionCycle(t *testing.T) {
	find := func(line string) (string, []string) {
		words, quote, _ := Words(line)
		return MatchFold(words[len(words)-1], quote, []Candidate{
			{Name: "240p-039.nes"}, {Name: "240pee.nes"}, {Name: "my game.nes"}, {Name: "my gift.nes"},
		})
	}
	var cycle completionCycle

	// The first Tab lists the names and keeps the line.
	line, cursor, names := cycle.tab("rom run 240p", 12, find)
	assert.Equal(t, "rom run 240p", line)
	assert.Equal(t, 12, cursor)
	assert.Equal(t, []string{"240p-039.nes", "240pee.nes"}, names)

	// Each further Tab shows the next name, then the typed word.
	for _, want := range []string{"rom run 240p-039.nes", "rom run 240pee.nes", "rom run 240p", "rom run 240p-039.nes"} {
		line, cursor, names = cycle.tab(line, cursor, find)
		assert.Equal(t, want, line)
		assert.Len(t, want, cursor)
		assert.Nil(t, names)
	}

	// A changed line starts a new completion. The text after the cursor stays.
	line, cursor, names = cycle.tab("rom run 240P x", 12, find)
	assert.Equal(t, "rom run 240P x", line)
	assert.Len(t, names, 2)
	line, cursor, _ = cycle.tab(line, cursor, find)
	assert.Equal(t, "rom run 240P-039.nes x", line)
	assert.Equal(t, 20, cursor)

	// Names are quoted like the typed word.
	line, cursor, _ = cycle.tab("run my", 6, find)
	assert.Equal(t, `run my\ g`, line)
	line, cursor, names = cycle.tab(line, cursor, find)
	assert.Len(t, names, 2)
	line, _, _ = cycle.tab(line, cursor, find)
	assert.Equal(t, `run my\ game.nes`, line)
	line, cursor, _ = cycle.tab(`run "my g`, 9, find)
	line, _, _ = cycle.tab(line, cursor, find)
	assert.Equal(t, `run "my game.nes`, line)
}

func TestCompletionListIsLimited(t *testing.T) {
	list := completionList(strings.Fields(strings.Repeat("name ", maxCompletionNames+5)))
	assert.Contains(t, list, "... and 5 more")
}

// The cycle removed a common prefix that differed in case, even when the user did not type it.
func TestCompletionCycleMixedCase(t *testing.T) {
	var cycle completionCycle
	find := func(line string) (string, []string) {
		return Choices("Game.nes", "game.txt")(strings.TrimPrefix(line, "run "), 0)
	}
	line, pos, _ := cycle.tab("run ", 4, find)
	for _, want := range []string{"run Game.nes", "run game.txt", "run "} {
		line, pos, _ = cycle.tab(line, pos, find)
		assert.Equal(t, want, line)
	}
}

// A literal backslash could escape the next separator or quote. Keep the completed word intact.
func TestCompletionWordBoundaries(t *testing.T) {
	for _, value := range []string{"a\\", "a\\ b", "a\\\"b", "a\u2003b", "a\\\\b", "a\\'b"} {
		for _, prefix := range []string{"", "\""} {
			_, quote, _ := Words(prefix)
			insert, names := Choices(value)("", quote)
			assert.Nil(t, names)
			args, err := Split("read " + prefix + insert + "next")
			assert.NoError(t, err, value)
			assert.Equal(t, []string{"read", value, "next"}, args, value)
		}
	}
}
