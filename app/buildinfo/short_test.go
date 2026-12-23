package buildinfo_test

import (
	"testing"

	"github.com/retroenv/retrogolib/app/buildinfo"
	"github.com/retroenv/retrogolib/assert"
)

func TestShort(t *testing.T) {
	for _, test := range []struct{ version, commit, want string }{
		{"", "", testDevelopmentVersion},
		{testDevelopmentVersion, "", testDevelopmentVersion},
		{testDevelopmentVersion, testRevision, "dev (abcdef0)"},
		{"v0.0.0-20261217234939-0ab09fec5fde+dirty", "", "dev (0ab09fe)"},
		{"v0.0.1-0.20261217234939-0ab09fec5fde", "abcdef", "dev (abcdef)"},
		{"1.2.3-snapshot", "abcd", "dev (abcd)"},
		{"1.2.3", testRevision, testModuleVersion},
		{testModuleVersion, "", testModuleVersion},
		{"beta", "", "beta"},
	} {
		assert.Equal(t, test.want, buildinfo.Short(test.version, test.commit))
	}
}
