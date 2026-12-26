package config

import (
	"strings"
	"testing"

	"github.com/retroenv/retrogolib/assert"
)

func TestDefaultValueEndsAtComma(t *testing.T) {
	cfg, err := Parse(strings.NewReader(""), Options{})
	assert.NoError(t, err)

	var values struct {
		Name string `config:"name,default=a,b"`
	}
	assert.NoError(t, cfg.Unmarshal(&values))
	assert.Equal(t, "a", values.Name)
}

func TestSectionNameWithBracket(t *testing.T) {
	_, err := Parse(strings.NewReader("[a] # see [b]\nkey = 1\n"), Options{})
	assert.ErrorContains(t, err, "cannot contain [ or ]")

	cfg, err := Parse(strings.NewReader("[a] # see [b]\nkey = 1\n"), Options{InlineComments: true})
	assert.NoError(t, err)

	var values struct {
		Key int `config:"a.key"`
	}
	assert.NoError(t, cfg.Unmarshal(&values))
	assert.Equal(t, 1, values.Key)
}

func TestUnquotedNumberIsNotString(t *testing.T) {
	for _, value := range []string{"true", "0x10", "1e5", "inf", "nan"} {
		cfg, err := Parse(strings.NewReader("name = "+value+"\n"), Options{})
		assert.NoError(t, err)

		var values struct {
			Name string `config:"name"`
		}
		assert.ErrorIs(t, cfg.Unmarshal(&values), ErrTypeMismatch, value)
	}

	cfg, err := Parse(strings.NewReader(`name = "1e5"`), Options{})
	assert.NoError(t, err)

	var values struct {
		Name string `config:"name"`
	}
	assert.NoError(t, cfg.Unmarshal(&values))
	assert.Equal(t, "1e5", values.Name)
}

func TestMarshalRawValueLoadsAgain(t *testing.T) {
	options := Options{
		RawValues:       true,
		InlineComments:  true,
		LiteralSections: []string{"literal"},
	}

	tests := []struct {
		name string

		valid bool
		value string
	}{
		{"plain", true, `x "y # z"`},
		{"comment", false, "x # y"},
		{"leading space", false, " x"},
		{"trailing space", false, "x "},
		{"line break", false, "x\ny"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Parse(strings.NewReader(""), options)
			assert.NoError(t, err)

			values := struct {
				Value string `config:"main.value"`
			}{Value: tt.value}
			err = cfg.Marshal(&values)
			if !tt.valid {
				assert.ErrorIs(t, err, ErrUnsupportedType)
				return
			}
			assert.NoError(t, err)

			data, err := cfg.SaveBytes()
			assert.NoError(t, err)
			loaded, err := Parse(strings.NewReader(string(data)), options)
			assert.NoError(t, err)
			assert.NoError(t, loaded.Unmarshal(&values))
			assert.Equal(t, tt.value, values.Value)
		})
	}

	// A literal section keeps comment characters.
	cfg, err := Parse(strings.NewReader(""), options)
	assert.NoError(t, err)
	literal := struct {
		Value string `config:"literal.value"`
	}{Value: "x # y"}
	assert.NoError(t, cfg.Marshal(&literal))
}

// The section name of a nested struct contains no tag options and no outer
// spaces.
func TestNestedStructTagSection(t *testing.T) {
	type values struct {
		Server struct {
			Host string
			Port int `config:"port"`
			TLS  struct {
				Level int
			} `config:" tls , required"`
		} `config:" server ,required"`
		Cache struct {
			Size int
		} `config:" app.cache "`
	}

	data := "[server]\nhost = \"a\"\nport = 1\n\n[server.tls]\nlevel = 2\n\n[app.cache]\nsize = 3\n"
	cfg := parseString(t, data, Options{})

	var loaded values
	assert.NoError(t, cfg.Unmarshal(&loaded))
	assert.Equal(t, "a", loaded.Server.Host)
	assert.Equal(t, 1, loaded.Server.Port)
	assert.Equal(t, 2, loaded.Server.TLS.Level)
	assert.Equal(t, 3, loaded.Cache.Size)

	empty := parseString(t, "", Options{})
	assert.NoError(t, empty.Marshal(loaded))
	assert.Equal(t, "[app.cache]\nsize = 3\n\n[server]\nhost = \"a\"\nport = 1\n\n[server.tls]\nlevel = 2\n",
		saveString(t, empty))
}
