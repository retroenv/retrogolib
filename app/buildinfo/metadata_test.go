package buildinfo_test

import (
	"runtime"
	"runtime/debug"
	"testing"

	"github.com/retroenv/retrogolib/app/buildinfo"
	"github.com/retroenv/retrogolib/assert"
)

// Test markers are separate from the implementation constants.
const (
	testDevelopmentVersion       = "dev"
	testDevelopmentModuleVersion = "(devel)"
	testModuleVersion            = "v1.2.3"
	testOverrideVersion          = "v2.0.0"
	testRevision                 = "abcdef0123456789"
	testOverrideCommit           = "abc"
	testBuildDate                = "release-date"
	testVCSTime                  = "2026-01-02T03:04:05Z"
	testVCSModifiedSetting       = "vcs.modified"
)

func TestResolveVersions(t *testing.T) {
	tests := []struct {
		name    string
		version string
		commit  string
		date    string
		info    *debug.BuildInfo
		want    buildinfo.Info
	}{
		{
			name: "no metadata",
			want: buildinfo.Info{Version: testDevelopmentVersion},
		},
		{
			name:    "explicit values without build information",
			version: testOverrideVersion,
			commit:  testOverrideCommit,
			date:    testBuildDate,
			want: buildinfo.Info{
				Version:   testOverrideVersion,
				Commit:    testOverrideCommit,
				BuildDate: testBuildDate,
			},
		},
		{
			name: "empty build information",
			info: &debug.BuildInfo{},
			want: buildinfo.Info{Version: testDevelopmentVersion},
		},
		{
			name: "development module",
			info: &debug.BuildInfo{Main: debug.Module{Version: testDevelopmentModuleVersion}},
			want: buildinfo.Info{Version: testDevelopmentVersion},
		},
		{
			name: "installed module",
			info: &debug.BuildInfo{Main: debug.Module{Version: testModuleVersion}},
			want: buildinfo.Info{Version: testModuleVersion},
		},
		{
			name:    "dev uses module version",
			version: testDevelopmentVersion,
			info:    &debug.BuildInfo{Main: debug.Module{Version: testModuleVersion}},
			want:    buildinfo.Info{Version: testModuleVersion},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, buildinfo.Resolve(buildinfo.Options{
				Version:   test.version,
				Commit:    test.commit,
				BuildDate: test.date,
			}, test.info))
		})
	}
}

func TestResolveOverrides(t *testing.T) {
	info := testBuildInfo()
	tests := []struct {
		name    string
		version string
		commit  string
		date    string
		info    *debug.BuildInfo
		want    buildinfo.Info
	}{
		{
			name:    "explicit version preserves other defaults",
			version: testOverrideVersion,
			info:    info,
			want: buildinfo.Info{
				Version:  testOverrideVersion,
				Commit:   testRevision,
				VCSTime:  testVCSTime,
				Modified: true,
			},
		},
		{
			name:   "explicit commit preserves other defaults",
			commit: testOverrideCommit,
			info:   info,
			want: buildinfo.Info{
				Version:  testModuleVersion,
				Commit:   testOverrideCommit,
				VCSTime:  testVCSTime,
				Modified: true,
			},
		},
		{
			name: "explicit date preserves VCS time",
			date: testBuildDate,
			info: info,
			want: buildinfo.Info{
				Version:   testModuleVersion,
				Commit:    testRevision,
				BuildDate: testBuildDate,
				VCSTime:   testVCSTime,
				Modified:  true,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, buildinfo.Resolve(buildinfo.Options{
				Version:   test.version,
				Commit:    test.commit,
				BuildDate: test.date,
			}, test.info))
		})
	}
	assert.Equal(t, testModuleVersion, info.Main.Version)
	assert.Equal(t, testRevision, info.Settings[0].Value)
}

func TestResolveExplicitValues(t *testing.T) {
	info := testBuildInfo()
	want := buildinfo.Info{
		Version:   testOverrideVersion,
		Commit:    testOverrideCommit,
		BuildDate: testBuildDate,
		VCSTime:   testVCSTime,
		Modified:  true,
	}
	assert.Equal(t, want, buildinfo.Resolve(buildinfo.Options{
		Version:   testOverrideVersion,
		Commit:    testOverrideCommit,
		BuildDate: testBuildDate,
	}, info))
}

func TestResolveVCS(t *testing.T) {
	info := testBuildInfo()
	tests := []struct {
		name    string
		version string
		commit  string
		date    string
		info    *debug.BuildInfo
		want    buildinfo.Info
	}{
		{
			name: "local modified build",
			info: &debug.BuildInfo{
				Main:     debug.Module{Version: testDevelopmentModuleVersion},
				Settings: info.Settings,
			},
			want: buildinfo.Info{
				Version:  testDevelopmentVersion,
				Commit:   testRevision,
				VCSTime:  testVCSTime,
				Modified: true,
			},
		},
		{
			name: "clean checkout",
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{
				{
					Key:   testVCSModifiedSetting,
					Value: "false",
				},
			}},
			want: buildinfo.Info{Version: testDevelopmentVersion},
		},
		{
			name: "invalid modified setting",
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{
				{
					Key:   testVCSModifiedSetting,
					Value: "invalid",
				},
			}},
			want: buildinfo.Info{Version: testDevelopmentVersion},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, buildinfo.Resolve(buildinfo.Options{
				Version:   test.version,
				Commit:    test.commit,
				BuildDate: test.date,
			}, test.info))
		})
	}
	assert.Equal(t, testModuleVersion, info.Main.Version)
	assert.Equal(t, testRevision, info.Settings[0].Value)
}

func TestRead(t *testing.T) {
	info, _ := debug.ReadBuildInfo()
	want := buildinfo.Resolve(buildinfo.Options{Version: testDevelopmentVersion}, info)
	assert.Equal(t, want, buildinfo.Read(buildinfo.Options{Version: testDevelopmentVersion}))
	metadata := buildinfo.Read(buildinfo.Options{
		Version:   testOverrideVersion,
		Commit:    testOverrideCommit,
		BuildDate: testBuildDate,
	})
	assert.Equal(t, testOverrideVersion, metadata.Version)
	assert.Equal(t, testOverrideCommit, metadata.Commit)
	assert.Equal(t, testBuildDate, metadata.BuildDate)
}

func TestVersion_FormatCompatibility(t *testing.T) {
	want := "v1.0.0 commit: abc built at: release-date built with: " + runtime.Version()
	assert.Equal(t, want, buildinfo.Version(testVersion, testOverrideCommit, testBuildDate))
}

func testBuildInfo() *debug.BuildInfo {
	return &debug.BuildInfo{
		Main: debug.Module{Version: testModuleVersion},
		Settings: []debug.BuildSetting{
			{
				Key:   "vcs.revision",
				Value: testRevision,
			},
			{
				Key:   "vcs.time",
				Value: testVCSTime,
			},
			{
				Key:   testVCSModifiedSetting,
				Value: "true",
			},
			{
				Key:   "unrelated",
				Value: "ignored",
			},
		},
	}
}

func TestResolveCommitMatching(t *testing.T) {
	info := testBuildInfo()
	tests := []struct {
		name    string
		options buildinfo.Options
		info    *debug.BuildInfo
		want    buildinfo.Info
	}{
		{
			name: "embedded metadata",
			info: info,
			want: buildinfo.Info{
				Version:  testModuleVersion,
				Commit:   testRevision,
				VCSTime:  testVCSTime,
				Modified: true,
			},
		},
		{
			name:    "matching short commit",
			options: buildinfo.Options{Commit: "abcdef0"},
			info:    info,
			want: buildinfo.Info{
				Version:  testModuleVersion,
				Commit:   "abcdef0",
				VCSTime:  testVCSTime,
				Modified: true,
			},
		},
		{
			name:    "different commit omits embedded time",
			options: buildinfo.Options{Commit: "987"},
			info:    info,
			want: buildinfo.Info{
				Version:  testModuleVersion,
				Commit:   "987",
				Modified: true,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, buildinfo.Resolve(test.options, test.info))
		})
	}
}

func TestResolveExplicitCommitTime(t *testing.T) {
	info := testBuildInfo()
	tests := []struct {
		name    string
		options buildinfo.Options
		info    *debug.BuildInfo
		want    buildinfo.Info
	}{
		{
			name: "explicit commit time overrides embedded time",
			options: buildinfo.Options{
				Commit:     testOverrideCommit,
				CommitTime: "commit-time",
				BuildDate:  testBuildDate,
			},
			info: info,
			want: buildinfo.Info{
				Version:   testModuleVersion,
				Commit:    testOverrideCommit,
				VCSTime:   "commit-time",
				BuildDate: testBuildDate,
				Modified:  true,
			},
		},
		{
			name: "explicit values without embedded metadata",
			options: buildinfo.Options{
				Version:    testOverrideVersion,
				Commit:     testOverrideCommit,
				CommitTime: testVCSTime,
			},
			want: buildinfo.Info{
				Version: testOverrideVersion,
				Commit:  testOverrideCommit,
				VCSTime: testVCSTime,
			},
		},
		{
			name:    "no embedded revision omits embedded time",
			options: buildinfo.Options{Commit: testOverrideCommit},
			info: &debug.BuildInfo{Settings: []debug.BuildSetting{{
				Key:   "vcs.time",
				Value: testVCSTime,
			}}},
			want: buildinfo.Info{
				Version: testDevelopmentVersion,
				Commit:  testOverrideCommit,
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, buildinfo.Resolve(test.options, test.info))
		})
	}
}

func TestReadCommitTime(t *testing.T) {
	info := buildinfo.Read(buildinfo.Options{
		Commit:     testOverrideCommit,
		CommitTime: testVCSTime,
	})
	assert.Equal(t, testOverrideCommit, info.Commit)
	assert.Equal(t, testVCSTime, info.VCSTime)
}
