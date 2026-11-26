package cli

import (
	"flag"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestExtractFlags(t *testing.T) {
	selected := flag.NewFlagSet("global", flag.ContinueOnError)
	port := selected.String("port", "", "")
	other := flag.NewFlagSet("local", flag.ContinueOnError)
	other.String("title", "", "")
	other.Bool("overwrite", false, "")

	args := []string{"src", "--title", "--port", "--overwrite", "--port=usb", "dst", "--", "--port", "literal"}
	extracted, rest := extractFlags(args, selected, other)
	assert.Equal(t, []string{"--port=usb"}, extracted)
	assert.Equal(t, []string{"src", "--title", "--port", "--overwrite", "dst", "--", "--port", "literal"}, rest)
	assert.NoError(t, selected.Parse(extracted))
	assert.Equal(t, "usb", *port)
}

func TestInterspersedArgs(t *testing.T) {
	flags := flag.NewFlagSet("tool", flag.ContinueOnError)
	length := flags.Int("length", 0, "")
	overwrite := flags.Bool("overwrite", true, "")
	title := flags.String("title", "", "")

	args := []string{"src", "--overwrite=false", "--length", "-1", "--title", "--", "dst", "--", "--overwrite"}
	parser := WrapFlagSet(flags)
	rest, err := parser.Parse(args)
	assert.NoError(t, err)
	assert.Equal(t, args, rest)

	parser.SetInterspersed(true)
	rest, err = parser.Parse(args)
	assert.NoError(t, err)
	assert.Equal(t, -1, *length)
	assert.False(t, *overwrite)
	assert.Equal(t, "--", *title)
	assert.Equal(t, []string{"src", "dst", "--overwrite"}, rest)
}

func TestInterspersedArgsMissingValue(t *testing.T) {
	flags := flag.NewFlagSet("tool", flag.ContinueOnError)
	flags.String("title", "", "")
	args := interspersedArgs([]string{"src", "--title"}, flags)
	assert.Equal(t, []string{"--title"}, args)
	assert.Error(t, flags.Parse(args))
}

func TestFlagSetInterspersedMalformedOption(t *testing.T) {
	flags := NewFlagSet("tool")
	flags.SetInterspersed(true)

	for _, option := range []string{"---overwrite", "-=overwrite", "--=overwrite"} {
		_, err := flags.Parse([]string{"src", option})
		assert.ErrorContains(t, err, "bad flag syntax")
		rest, err := flags.Parse([]string{"src", "--", option})
		assert.NoError(t, err)
		assert.Equal(t, []string{"src", option}, rest)
	}
}
