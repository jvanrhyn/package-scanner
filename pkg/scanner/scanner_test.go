package scanner

import (
	"testing"
)

func TestExtractPackageInfo_NuGet(t *testing.T) {
	ps := NewPackageScanner("nupkg", "NuGet", nil)

	tests := []struct {
		name     string
		filename string
		wantName string
		wantVer  string
		wantErr  bool
	}{
		{
			name:     "NuGet package with four-part version",
			filename: "System.Net.Http.4.3.0.0.nupkg",
			wantName: "System.Net.Http",
			wantVer:  "4.3.0.0",
		},
		{
			name:     "NuGet package with prerelease suffix",
			filename: "Microsoft.Extensions.Logging.8.0.0-rc.1.nupkg",
			wantName: "Microsoft.Extensions.Logging",
			wantVer:  "8.0.0-rc.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg, err := ps.ExtractPackageInfo(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractPackageInfo(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if pkg.Name != tt.wantName {
				t.Errorf("ExtractPackageInfo(%q).Name = %q, want %q", tt.filename, pkg.Name, tt.wantName)
			}
			if pkg.Version != tt.wantVer {
				t.Errorf("ExtractPackageInfo(%q).Version = %q, want %q", tt.filename, pkg.Version, tt.wantVer)
			}
			if pkg.Ecosystem != "NuGet" {
				t.Errorf("ExtractPackageInfo(%q).Ecosystem = %q, want %q", tt.filename, pkg.Ecosystem, "NuGet")
			}
		})
	}
}

func TestExtractPackageInfo_NPM(t *testing.T) {
	ps := NewPackageScanner("tgz", "npm", nil)

	tests := []struct {
		name     string
		filename string
		wantName string
		wantVer  string
		wantErr  bool
	}{
		{
			name:     "standard NPM package",
			filename: "express-4.18.2.tgz",
			wantName: "express",
			wantVer:  "4.18.2",
		},
		{
			name:     "NPM package with hyphens in name",
			filename: "body-parser-1.20.1.tgz",
			wantName: "body-parser",
			wantVer:  "1.20.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg, err := ps.ExtractPackageInfo(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractPackageInfo(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if pkg.Name != tt.wantName {
				t.Errorf("ExtractPackageInfo(%q).Name = %q, want %q", tt.filename, pkg.Name, tt.wantName)
			}
			if pkg.Version != tt.wantVer {
				t.Errorf("ExtractPackageInfo(%q).Version = %q, want %q", tt.filename, pkg.Version, tt.wantVer)
			}
		})
	}
}

func TestExtractPackageInfo_Python(t *testing.T) {
	ps := NewPackageScanner("whl", "PyPI", nil)

	tests := []struct {
		name     string
		filename string
		wantName string
		wantVer  string
		wantErr  bool
	}{
		{
			name:     "standard Python wheel",
			filename: "requests-2.31.0-py3-none-any.whl",
			wantName: "requests",
			wantVer:  "2.31.0",
		},
		{
			name:     "Python wheel with underscore",
			filename: "my_package-1.0.0-py3-none-any.whl",
			wantName: "my_package",
			wantVer:  "1.0.0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg, err := ps.ExtractPackageInfo(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractPackageInfo(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if pkg.Name != tt.wantName {
				t.Errorf("ExtractPackageInfo(%q).Name = %q, want %q", tt.filename, pkg.Name, tt.wantName)
			}
			if pkg.Version != tt.wantVer {
				t.Errorf("ExtractPackageInfo(%q).Version = %q, want %q", tt.filename, pkg.Version, tt.wantVer)
			}
		})
	}
}

func TestExtractPackageInfo_Java(t *testing.T) {
	ps := NewPackageScanner("jar", "Maven", nil)

	tests := []struct {
		name     string
		filename string
		wantName string
		wantVer  string
		wantErr  bool
	}{
		{
			name:     "standard Java jar",
			filename: "commons-lang3-3.12.0.jar",
			wantName: "commons-lang3",
			wantVer:  "3.12.0",
		},
		{
			name:     "Java jar without patch version",
			filename: "guava-31.1.jar",
			wantName: "guava",
			wantVer:  "31.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pkg, err := ps.ExtractPackageInfo(tt.filename)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ExtractPackageInfo(%q) error = %v, wantErr %v", tt.filename, err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if pkg.Name != tt.wantName {
				t.Errorf("ExtractPackageInfo(%q).Name = %q, want %q", tt.filename, pkg.Name, tt.wantName)
			}
			if pkg.Version != tt.wantVer {
				t.Errorf("ExtractPackageInfo(%q).Version = %q, want %q", tt.filename, pkg.Version, tt.wantVer)
			}
		})
	}
}

func TestDetermineEcosystem(t *testing.T) {
	tests := []struct {
		extension string
		want      string
	}{
		{"nupkg", "NuGet"},
		{"tgz", "npm"},
		{"tar.gz", "npm"},
		{"whl", "PyPI"},
		{"egg", "PyPI"},
		{"jar", "Maven"},
		{"gem", "RubyGems"},
		{"deb", "Debian"},
		{"rpm", "RPM"},
		{"unknown", "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.extension, func(t *testing.T) {
			got := determineEcosystem(tt.extension)
			if got != tt.want {
				t.Errorf("determineEcosystem(%q) = %q, want %q", tt.extension, got, tt.want)
			}
		})
	}
}

func TestNewPackageScanner(t *testing.T) {
	// Test that leading dot is stripped from extension
	ps := NewPackageScanner(".nupkg", "", nil)
	if ps.FileExtension != "nupkg" {
		t.Errorf("expected extension 'nupkg', got %q", ps.FileExtension)
	}
	if ps.Ecosystem != "NuGet" {
		t.Errorf("expected ecosystem 'NuGet', got %q", ps.Ecosystem)
	}

	// Test that explicit ecosystem is preserved
	ps2 := NewPackageScanner("tgz", "custom", nil)
	if ps2.Ecosystem != "custom" {
		t.Errorf("expected ecosystem 'custom', got %q", ps2.Ecosystem)
	}
}
