package scanner

import (
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

var noopLogger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))

// ── parseProjectFilePackages ──────────────────────────────────────────────────

func TestParseProjectFilePackages_AttributeVersion(t *testing.T) {
	content := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
    <PackageReference Include="Microsoft.Extensions.Logging" Version="8.0.0" />
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "test.csproj", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
		{Name: "Microsoft.Extensions.Logging", Version: "8.0.0", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_ChildElementVersion(t *testing.T) {
	content := `<Project>
  <ItemGroup>
    <PackageReference Include="Serilog">
      <Version>3.1.1</Version>
    </PackageReference>
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "test.csproj", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "Serilog", Version: "3.1.1", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_UpdateAttribute(t *testing.T) {
	content := `<Project>
  <ItemGroup>
    <PackageReference Update="System.Text.Json" Version="8.0.5" />
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "test.targets", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "System.Text.Json", Version: "8.0.5", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_PackageVersionItems(t *testing.T) {
	// Central Package Management (Directory.Packages.props style)
	content := `<Project>
  <ItemGroup>
    <PackageVersion Include="NUnit" Version="4.1.0" />
    <PackageVersion Include="NUnit3TestAdapter" Version="4.5.0" />
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "Directory.Packages.props", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "NUnit", Version: "4.1.0", Ecosystem: "NuGet"},
		{Name: "NUnit3TestAdapter", Version: "4.5.0", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_SkipsMissingVersion(t *testing.T) {
	content := `<Project Sdk="Microsoft.NET.Sdk.Web">
  <ItemGroup>
    <PackageReference Include="Microsoft.AspNetCore.App" />
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "test.csproj", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Only the package with an explicit version should be returned.
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_SkipsMSBuildVariableVersion(t *testing.T) {
	content := `<Project>
  <ItemGroup>
    <PackageReference Include="SomeLib" Version="$(SomeLibVersion)" />
    <PackageReference Include="OtherLib" Version="2.0.0" />
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "test.csproj", content)
	pkgs, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "OtherLib", Version: "2.0.0", Ecosystem: "NuGet"},
	})
}

// ── parseSolutionFile ─────────────────────────────────────────────────────────

func TestParseSolutionFile(t *testing.T) {
	dir := t.TempDir()

	// Create a project file in a sub-directory.
	projDir := filepath.Join(dir, "src", "MyApp")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	projContent := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
  </ItemGroup>
</Project>`
	if err := os.WriteFile(filepath.Join(projDir, "MyApp.csproj"), []byte(projContent), 0644); err != nil {
		t.Fatal(err)
	}

	slnContent := `
Microsoft Visual Studio Solution File, Format Version 12.00
Project("{FAE04EC0-301F-11D3-BF4B-00C04F79EFBC}") = "MyApp", "src/MyApp/MyApp.csproj", "{12345678-1234-1234-1234-123456789012}"
EndProject
`
	slnPath := filepath.Join(dir, "MyApp.sln")
	if err := os.WriteFile(slnPath, []byte(slnContent), 0644); err != nil {
		t.Fatal(err)
	}

	pkgs, err := parseSolutionFile(slnPath, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
	})
}

// ── parseSolutionXFile ────────────────────────────────────────────────────────

func TestParseSolutionXFile_FlatAndNested(t *testing.T) {
	dir := t.TempDir()

	writeProj := func(relPath, pkgName, pkgVer string) {
		absDir := filepath.Join(dir, filepath.Dir(relPath))
		if err := os.MkdirAll(absDir, 0755); err != nil {
			t.Fatal(err)
		}
		content := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="` + pkgName + `" Version="` + pkgVer + `" />
  </ItemGroup>
</Project>`
		if err := os.WriteFile(filepath.Join(dir, relPath), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	writeProj("src/App/App.csproj", "Serilog", "3.1.1")
	writeProj("src/Lib/Lib.csproj", "AutoMapper", "12.0.1")

	slnxContent := `<Solution>
  <Project Path="src/App/App.csproj" />
  <Folder Name="/tests/">
    <Project Path="src/Lib/Lib.csproj" />
  </Folder>
</Solution>`
	slnxPath := filepath.Join(dir, "MyApp.slnx")
	if err := os.WriteFile(slnxPath, []byte(slnxContent), 0644); err != nil {
		t.Fatal(err)
	}

	pkgs, err := parseSolutionXFile(slnxPath, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, pkgs, []PackageInfo{
		{Name: "Serilog", Version: "3.1.1", Ecosystem: "NuGet"},
		{Name: "AutoMapper", Version: "12.0.1", Ecosystem: "NuGet"},
	})
}

func TestParseSolutionXFile_DeduplicatesAcrossProjects(t *testing.T) {
	dir := t.TempDir()

	sharedPkg := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
  </ItemGroup>
</Project>`

	for _, sub := range []string{"A", "B"} {
		d := filepath.Join(dir, sub)
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, sub+".csproj"), []byte(sharedPkg), 0644); err != nil {
			t.Fatal(err)
		}
	}

	slnxContent := `<Solution>
  <Project Path="A/A.csproj" />
  <Project Path="B/B.csproj" />
</Solution>`
	slnxPath := filepath.Join(dir, "Shared.slnx")
	if err := os.WriteFile(slnxPath, []byte(slnxContent), 0644); err != nil {
		t.Fatal(err)
	}

	pkgs, err := parseSolutionXFile(slnxPath, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("expected 1 deduplicated package, got %d", len(pkgs))
	}
}

// ── path-traversal protection ─────────────────────────────────────────────────

func TestCollectProjectPackages_PathTraversalRejected(t *testing.T) {
	cases := []struct {
		name    string
		write   func(dir, path string) error
		parse   func(path string, logger *slog.Logger) ([]PackageInfo, error)
	}{
		{
			name: "sln with traversal path",
			write: func(dir, path string) error {
				content := `
Microsoft Visual Studio Solution File, Format Version 12.00
Project("{FAE04EC0-301F-11D3-BF4B-00C04F79EFBC}") = "Evil", "../../evil/Evil.csproj", "{00000000-0000-0000-0000-000000000001}"
EndProject
`
				return os.WriteFile(path, []byte(content), 0644)
			},
			parse: parseSolutionFile,
		},
		{
			name: "slnx with traversal path",
			write: func(dir, path string) error {
				content := `<Solution>
  <Project Path="../../evil/Evil.csproj" />
</Solution>`
				return os.WriteFile(path, []byte(content), 0644)
			},
			parse: parseSolutionXFile,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			solPath := filepath.Join(dir, "test.sln")
			if err := tc.write(dir, solPath); err != nil {
				t.Fatal(err)
			}
			pkgs, err := tc.parse(solPath, noopLogger)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(pkgs) != 0 {
				t.Fatalf("expected 0 packages; traversal path should be rejected, got %d: %v", len(pkgs), pkgs)
			}
		})
	}
}

// ── helpers ───────────────────────────────────────────────────────────────────

func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("writeTempFile: %v", err)
	}
	return path
}

func TestParseProjectFilePackages_ChildElementVersionWithWhitespace(t *testing.T) {
	content := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Serilog">
      <Version>
        3.1.1
      </Version>
    </PackageReference>
  </ItemGroup>
</Project>`
	path := writeTempFile(t, "App.csproj", content)
	got, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, got, []PackageInfo{
		{Name: "Serilog", Version: "3.1.1", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_ConditionalChooseWhen(t *testing.T) {
	content := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
  </ItemGroup>
  <Choose>
    <When Condition="'$(TargetFramework)' == 'net48'">
      <ItemGroup>
        <PackageReference Include="System.Memory" Version="4.5.5" />
      </ItemGroup>
    </When>
  </Choose>
</Project>`
	path := writeTempFile(t, "App.csproj", content)
	got, err := parseProjectFilePackages(path, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, got, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
		{Name: "System.Memory", Version: "4.5.5", Ecosystem: "NuGet"},
	})
}

func TestParseProjectFilePackages_CentralPackageManagement(t *testing.T) {
	dir := t.TempDir()

	propsContent := `<Project>
  <ItemGroup>
    <PackageVersion Include="Newtonsoft.Json" Version="13.0.3" />
    <PackageVersion Include="Serilog" Version="3.1.1" />
  </ItemGroup>
</Project>`
	if err := os.WriteFile(filepath.Join(dir, "Directory.Packages.props"), []byte(propsContent), 0600); err != nil {
		t.Fatalf("writing Directory.Packages.props: %v", err)
	}

	csprojContent := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" />
    <PackageReference Include="Serilog" />
  </ItemGroup>
</Project>`
	csprojPath := filepath.Join(dir, "App.csproj")
	if err := os.WriteFile(csprojPath, []byte(csprojContent), 0600); err != nil {
		t.Fatalf("writing App.csproj: %v", err)
	}

	got, err := parseProjectFilePackages(csprojPath, noopLogger)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	assertPackages(t, got, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
		{Name: "Serilog", Version: "3.1.1", Ecosystem: "NuGet"},
	})
}

func TestScanDirectory_ManifestCsproj(t *testing.T) {
	dir := t.TempDir()

	content := `<Project Sdk="Microsoft.NET.Sdk">
  <ItemGroup>
    <PackageReference Include="Newtonsoft.Json" Version="13.0.3" />
  </ItemGroup>
</Project>`
	if err := os.WriteFile(filepath.Join(dir, "App.csproj"), []byte(content), 0600); err != nil {
		t.Fatalf("writing App.csproj: %v", err)
	}

	s := NewPackageScanner("csproj", "NuGet", noopLogger)
	got, err := s.ScanDirectory(dir)
	if err != nil {
		t.Fatalf("ScanDirectory error: %v", err)
	}
	assertPackages(t, got, []PackageInfo{
		{Name: "Newtonsoft.Json", Version: "13.0.3", Ecosystem: "NuGet"},
	})
}

func sortPackages(pkgs []PackageInfo) {
	sort.Slice(pkgs, func(i, j int) bool {
		ki := pkgs[i].Name + "@" + pkgs[i].Version
		kj := pkgs[j].Name + "@" + pkgs[j].Version
		return ki < kj
	})
}

func assertPackages(t *testing.T, got, want []PackageInfo) {
	t.Helper()
	sortPackages(got)
	sortPackages(want)
	if len(got) != len(want) {
		t.Fatalf("package count: got %d, want %d\n  got:  %v\n  want: %v", len(got), len(want), got, want)
	}
	for i, w := range want {
		g := got[i]
		if g.Name != w.Name || g.Version != w.Version || g.Ecosystem != w.Ecosystem {
			t.Errorf("package[%d]: got {%s %s %s}, want {%s %s %s}",
				i, g.Name, g.Version, g.Ecosystem,
				w.Name, w.Version, w.Ecosystem)
		}
	}
}
