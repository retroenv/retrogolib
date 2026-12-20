package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func parseString(t *testing.T, data string, options Options) *Config {
	t.Helper()
	c, err := Parse(strings.NewReader(data), options)
	assert.NoError(t, err)
	return c
}

func saveString(t *testing.T, c *Config) string {
	t.Helper()
	data, err := c.SaveBytes()
	assert.NoError(t, err)
	return string(data)
}

func TestSaveBytes_UnchangedLayout(t *testing.T) {
	for _, data := range []string{
		"",
		"name = \"a\"\n",
		"name = \"a\"\n\n[s]\nx = 1\n",
		"# c\r\nname = \"a\"\r\n[s]\r\nx = 1 # i\r\n",
	} {
		c := parseString(t, data, Options{InlineComments: true})
		assert.Equal(t, data, saveString(t, c))
	}
}

func TestSaveBytes_NewKeys(t *testing.T) {
	// Z comes before Y to show that Save sorts new keys by name, not by field order.
	type values struct {
		Root  int
		Z     int `config:"a.z"`
		Y     int `config:"a.y"`
		Value int `config:"c.value"`
	}

	tests := []struct {
		input string
		want  string
	}{
		{
			input: "[a]\nx = 1\n\n# about b\n[b]\ny = 2\n",
			want:  "root = 1\n[a]\nx = 1\ny = 3\nz = 2\n\n# about b\n[b]\ny = 2\n\n[c]\nvalue = 4\n",
		},
		{
			input: "# top\nfirst = 0\n[a]\n",
			want:  "# top\nfirst = 0\nroot = 1\n[a]\ny = 3\nz = 2\n\n[c]\nvalue = 4\n",
		},
	}

	for _, tt := range tests {
		c := parseString(t, tt.input, Options{})
		assert.NoError(t, c.Marshal(values{
			Root:  1,
			Z:     2,
			Y:     3,
			Value: 4,
		}))
		got := saveString(t, c)
		assert.Equal(t, tt.want, got)

		var loaded values
		assert.NoError(t, parseString(t, got, Options{}).Unmarshal(&loaded))
		assert.Equal(t, values{
			Root:  1,
			Z:     2,
			Y:     3,
			Value: 4,
		}, loaded)
	}
}

func TestMarshal_KeepsHexNotation(t *testing.T) {
	c := parseString(t, "base = 0x8000\n", Options{})
	assert.NoError(t, c.Marshal(struct{ Base int }{0xC000}))
	assert.Equal(t, "base = 0xC000\n", saveString(t, c))
}

func TestMarshal_NamedTypes(t *testing.T) {
	type mode string
	type level int

	c := &Config{}
	assert.NoError(t, c.Marshal(struct {
		Level level
		Mode  mode
	}{
		Level: 2,
		Mode:  "fast",
	}))
	assert.Equal(t, "level = 2\nmode = \"fast\"\n", saveString(t, c))
}

func TestMarshal_RawValueLineBreak(t *testing.T) {
	c := parseString(t, "", Options{RawValues: true})
	err := c.Marshal(struct{ A string }{"1\n[injected]"})
	assert.ErrorIs(t, err, ErrUnsupportedType)
	assert.Equal(t, "", saveString(t, c))
}

func TestUnmarshal_Overflow(t *testing.T) {
	var number struct{ V int32 }
	err := parseString(t, "v = 4294967297\n", Options{}).Unmarshal(&number)
	assert.ErrorIs(t, err, ErrTypeMismatch)
	assert.Equal(t, int32(0), number.V)

	var float struct{ V float32 }
	err = parseString(t, "v = 1e300\n", Options{}).Unmarshal(&float)
	assert.ErrorIs(t, err, ErrTypeMismatch)
}

func TestParse_SeparatorInNames(t *testing.T) {
	parseString(t, "[a]\nb:c = 1\n[a:b]\nc = 2\n", Options{})
}

func TestMarshal_Float32(t *testing.T) {
	c := &Config{}
	assert.NoError(t, c.Marshal(struct {
		Double float64
		Single float32
	}{
		Double: 0.1,
		Single: 0.1,
	}))
	got := saveString(t, c)
	assert.Equal(t, "double = 0.1\nsingle = 0.1\n", got)

	var loaded struct {
		Double float64
		Single float32
	}
	assert.NoError(t, parseString(t, got, Options{}).Unmarshal(&loaded))
	assert.Equal(t, float32(0.1), loaded.Single)
	assert.Equal(t, 0.1, loaded.Double)
}

func TestSaveBytes_KeepsFloatNotation(t *testing.T) {
	data := "a = 1.10\nb = 1e3\n"
	assert.Equal(t, data, saveString(t, parseString(t, data, Options{})))
}

func TestParse_MultiByteCommentCharacter(t *testing.T) {
	c := parseString(t, "\u00a7 note\na = 1 \u00a7 inline\n", Options{
		CommentPrefixes: "\u00a7",
		InlineComments:  true,
	})
	assert.Len(t, c.comments, 1)
	assert.Equal(t, "note", c.comments[0].Text)

	// The first byte of "\u00e9" is 0xC3. It is not the character U+00C3.
	c = parseString(t, "\u00e9 = 1\n", Options{CommentPrefixes: "\u00c3"})
	assert.Len(t, c.comments, 0)
	assert.Len(t, c.sections[""], 1)
}

func TestSaveBytes_NewKeysKeepCRLF(t *testing.T) {
	c := parseString(t, "[a]\r\nx = 1\r\n", Options{})
	assert.NoError(t, c.Marshal(struct {
		Root  int
		Value int `config:"b.value"`
		Y     int `config:"a.y"`
	}{
		Root:  1,
		Value: 3,
		Y:     2,
	}))
	assert.Equal(t, "root = 1\r\n[a]\r\nx = 1\r\ny = 2\r\n\r\n[b]\r\nvalue = 3\r\n", saveString(t, c))
}

// strings.ToLower replaces an invalid byte with three bytes. Thus the stored
// key can be longer than the key in the file.
func TestParse_KeyLengthAfterNormalization(t *testing.T) {
	data := "\xff" + strings.Repeat("a", maxNameLength-1) + " = 1\n"
	_, err := Parse(strings.NewReader(data), Options{})
	assert.ErrorIs(t, err, ErrKeyNameTooLong)

	c := parseString(t, data, Options{CaseSensitive: true})
	assert.Equal(t, data, saveString(t, c))
}

// saveTestConfig returns a configuration whose saved form differs from the
// content that the tests write first.
func saveTestConfig(t *testing.T) *Config {
	t.Helper()
	return parseString(t, "name = \"new\"\n", Options{})
}

// assertNoTempFiles asserts that dir holds only the expected entries.
func assertNoTempFiles(t *testing.T, dir string, expected ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	assert.NoError(t, err)

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	assert.Equal(t, expected, names)
}

func TestSaveAs_KeepsOldFileOnFailure(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop the creation of files")
	}

	dir := t.TempDir()
	filename := filepath.Join(dir, "app.ini")
	assert.NoError(t, os.WriteFile(filename, []byte("name = \"old\"\n"), 0o644))
	assert.NoError(t, os.Chmod(dir, 0o555))
	t.Cleanup(func() {
		_ = os.Chmod(dir, 0o755)
	})

	err := saveTestConfig(t).SaveAs(filename)
	assert.ErrorContains(t, err, "creating temporary file")

	data, err := os.ReadFile(filename)
	assert.NoError(t, err)
	assert.Equal(t, "name = \"old\"\n", string(data))
	assertNoTempFiles(t, dir, "app.ini")
}

func TestSaveAs_KeepsFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not support Unix permission bits")
	}

	dir := t.TempDir()
	filename := filepath.Join(dir, "app.ini")
	assert.NoError(t, os.WriteFile(filename, []byte("name = \"old\"\n"), 0o600))
	assert.NoError(t, os.Chmod(filename, 0o640))

	assert.NoError(t, saveTestConfig(t).SaveAs(filename))

	info, err := os.Stat(filename)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
	assertNoTempFiles(t, dir, "app.ini")
}

func TestSaveAs_NewFile(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "app.ini")

	assert.NoError(t, saveTestConfig(t).SaveAs(filename))

	data, err := os.ReadFile(filename)
	assert.NoError(t, err)
	assert.Equal(t, "name = \"new\"\n", string(data))
	assertNoTempFiles(t, dir, "app.ini")
}

func TestSaveAs_FollowsSymbolicLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.ini")
	link := filepath.Join(dir, "link.ini")
	assert.NoError(t, os.WriteFile(target, []byte("name = \"old\"\n"), 0o644))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}

	assert.NoError(t, saveTestConfig(t).SaveAs(link))

	info, err := os.Lstat(link)
	assert.NoError(t, err)
	assert.True(t, info.Mode()&os.ModeSymlink != 0, "link must stay a symbolic link")

	data, err := os.ReadFile(target)
	assert.NoError(t, err)
	assert.Equal(t, "name = \"new\"\n", string(data))
	assertNoTempFiles(t, dir, "link.ini", "target.ini")
}

// A load and a save keep the bytes of each line whose value is unchanged:
// the key case, the spacing around "=", the quote style, and the case of
// hexadecimal digits.
func TestSaveBytes_UnchangedValuesKeepBytes(t *testing.T) {
	inputs := []string{
		"Name=\"a\"\n  Mode   =   fast\nColor = 0x0a\nRatio = 1.50\nOn=true\n",
		"[S]\r\nKey = 'quoted'\r\nx=+5 # note\r\n",
		"\uFEFFname = 1\n",
		"name = 1",
	}

	for _, data := range inputs {
		c := parseString(t, data, Options{InlineComments: true})
		assert.Equal(t, data, saveString(t, c))
	}
}

func TestSaveBytes_MarshalOfSameValuesKeepsBytes(t *testing.T) {
	const data = "Name=\"a\"\nColor = 0x0a\nRatio = 0.10\nOn=true\n[S]\ncount=+5\n"
	type values struct {
		Color int
		Name  string
		On    bool
		Ratio float32

		Count int `config:"s.count"`
	}

	c := parseString(t, data, Options{})
	var v values
	assert.NoError(t, c.Unmarshal(&v))
	assert.NoError(t, c.Marshal(v))
	assert.Equal(t, data, saveString(t, c))

	v.Count = 6
	assert.NoError(t, c.Marshal(v))
	assert.Equal(t, "Name=\"a\"\nColor = 0x0a\nRatio = 0.10\nOn=true\n[S]\ncount = 6\n", saveString(t, c))
}
