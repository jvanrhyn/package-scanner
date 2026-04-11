package scanner

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// slnProjectRegex matches project entries in classic .sln files:
//
//	Project("{type-guid}") = "Name", "relative/path/Project.csproj", "{proj-guid}"
var slnProjectRegex = regexp.MustCompile(`(?im)^\s*Project\("[^"]*"\)\s*=\s*"[^"]*"\s*,\s*"([^"]+\.(?:cs|vb|fs)proj)"`)

// slnxProjectRegex matches <Project Path=".../*.csproj"> elements at any
// nesting depth in .slnx XML files.
var slnxProjectRegex = regexp.MustCompile(`(?i)<Project[^>]+Path\s*=\s*"([^"]+\.(?:cs|vb|fs)proj)"`)

// msbuildPackageRef captures a single <PackageReference> or <PackageVersion> entry.
// Version may appear as an XML attribute or as a child element.
type msbuildPackageRef struct {
	Include     string `xml:"Include,attr"`
	Update      string `xml:"Update,attr"`
	VersionAttr string `xml:"Version,attr"`
	VersionElem string `xml:"Version"`
}

func (r msbuildPackageRef) packageName() string {
	if r.Include != "" {
		return r.Include
	}
	return r.Update
}

func (r msbuildPackageRef) packageVersion() string {
	if r.VersionAttr != "" {
		return strings.TrimSpace(r.VersionAttr)
	}
	return strings.TrimSpace(r.VersionElem)
}

// parseProjectFilePackages extracts NuGet package references from an SDK-style
// MSBuild file (.csproj, .vbproj, .fsproj, .targets, .props). Both
// <PackageReference> and <PackageVersion> items are collected at any XML nesting
// depth, including inside <Choose>/<When> conditional blocks. Entries without a
// concrete version are resolved via Central Package Management (CPM); those that
// remain unresolved (e.g. implicit framework meta-packages) are silently skipped.
//
// Explicit in-project versions always win over CPM-resolved ones. Duplicate
// package names (case-insensitive) are deduplicated, keeping the first occurrence.
//
// MSBuild property expressions ($(…), @(…), %(…)) are intentionally excluded as
// they require build-time evaluation to resolve.
func parseProjectFilePackages(path string, logger *slog.Logger) ([]PackageInfo, error) {
	resolved, unresolved, err := parsePackageRefs(path, logger)
	if err != nil {
		return nil, err
	}

	// Deduplicate: track seen package names (case-insensitive) so that explicit
	// in-project versions take precedence over any CPM-resolved ones.
	seen := make(map[string]bool, len(resolved))
	deduped := make([]PackageInfo, 0, len(resolved))
	for _, p := range resolved {
		key := strings.ToLower(p.Name)
		if !seen[key] {
			seen[key] = true
			deduped = append(deduped, p)
		}
	}

	if len(unresolved) > 0 {
		cpmVersions, cpmErr := findCPMVersions(filepath.Dir(path), logger)
		if cpmErr != nil {
			return nil, cpmErr
		}
		for _, name := range unresolved {
			key := strings.ToLower(name)
			if seen[key] {
				continue // explicit in-project version already present
			}
			if ver, ok := cpmVersions[key]; ok {
				seen[key] = true
				deduped = append(deduped, PackageInfo{
					Name:      name,
					Version:   ver,
					Ecosystem: "NuGet",
				})
			} else {
				logger.Debug("No CPM version found for unversioned package reference",
					"package", name, "file", path)
			}
		}
	}

	return deduped, nil
}

// parsePackageRefs is the low-level token-based parser for MSBuild XML files.
// It walks every XML token — including those nested inside <Choose>/<When> and
// other conditional constructs that struct-based xml.Unmarshal skips — and
// collects every <PackageReference> and <PackageVersion> element. Elements with
// a resolved concrete version are returned in resolved; those with no version
// string (potential CPM candidates) are returned in unresolved. MSBuild property
// expressions ($(…), @(…), %(…)) are treated as unresolvable and omitted from
// both return slices.
func parsePackageRefs(path string, logger *slog.Logger) (resolved []PackageInfo, unresolved []string, err error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("reading %s: %w", path, err)
	}

	dec := xml.NewDecoder(bytes.NewReader(data))
	for {
		tok, tokErr := dec.Token()
		if tokErr == io.EOF {
			break
		}
		if tokErr != nil {
			return nil, nil, fmt.Errorf("parsing XML in %s: %w", path, tokErr)
		}

		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != "PackageReference" && se.Name.Local != "PackageVersion" {
			continue
		}

		var ref msbuildPackageRef
		if decErr := dec.DecodeElement(&ref, &se); decErr != nil {
			logger.Debug("Skipping malformed package reference", "file", path, "error", decErr)
			continue
		}

		name := ref.packageName()
		if name == "" {
			continue
		}
		ver := ref.packageVersion() // already TrimSpace'd
		if ver == "" {
			unresolved = append(unresolved, name)
			continue
		}

		// Skip MSBuild expressions: property $(…), item @(…), metadata %(…).
		// Use Contains rather than HasPrefix to also catch embedded expressions
		// like "1.0.$(BuildNumber)". Match the opening digraph rather than bare
		// $/@/% to avoid rejecting URI-encoded pre-release tags (1.0.0-%2B001).
		if strings.Contains(ver, "$(") || strings.Contains(ver, "@(") || strings.Contains(ver, "%(") {
			logger.Debug("Skipping package reference with variable version",
				"package", name, "version", ver, "file", path)
			continue
		}

		resolved = append(resolved, PackageInfo{
			Name:      name,
			Version:   ver,
			Ecosystem: "NuGet",
		})
	}

	return resolved, unresolved, nil
}

// findCPMVersions walks the directory tree upward from dir looking for a
// Directory.Packages.props file (Central Package Management). Returns a
// lowercase-keyed map of package name → version for case-insensitive lookup.
// The walk stops at the first file found (closest ancestor wins) or at the
// filesystem root. If a Directory.Packages.props is found but cannot be parsed,
// an error is returned rather than silently skipping to a parent directory.
func findCPMVersions(dir string, logger *slog.Logger) (map[string]string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolving absolute path for %s: %w", dir, err)
	}

	versions := make(map[string]string)
	current := abs
	for {
		propsPath := filepath.Join(current, "Directory.Packages.props")
		// Use parsePackageRefs directly (not parseProjectFilePackages) to avoid
		// infinite recursion if Directory.Packages.props itself has unversioned refs.
		resolved, _, parseErr := parsePackageRefs(propsPath, logger)
		if parseErr == nil {
			for _, p := range resolved {
				// NuGet package IDs are case-insensitive; normalise to lowercase.
				versions[strings.ToLower(p.Name)] = p.Version
			}
			return versions, nil
		}
		// File not found — keep walking upward.
		if errors.Is(parseErr, os.ErrNotExist) {
			parent := filepath.Dir(current)
			if parent == current {
				break // reached filesystem root
			}
			current = parent
			continue
		}
		// File exists but is malformed — don't silently skip to a parent.
		return nil, parseErr
	}
	return versions, nil
}

// parseSolutionFile parses a classic Visual Studio .sln file, resolves each
// referenced project file (.csproj / .vbproj / .fsproj) relative to the
// solution directory, and collects all NuGet package references from those
// projects.
func parseSolutionFile(slnPath string, logger *slog.Logger) ([]PackageInfo, error) {
	data, err := os.ReadFile(slnPath)
	if err != nil {
		return nil, fmt.Errorf("reading solution %s: %w", slnPath, err)
	}

	matches := slnProjectRegex.FindAllStringSubmatch(string(data), -1)

	return collectProjectPackages(filepath.Dir(slnPath), matches, slnPath, logger)
}

// parseSolutionXFile parses a .slnx (XML-based solution) file introduced with
// Visual Studio 2022 17.x. Project elements may be nested inside <Folder>
// elements at arbitrary depth; all are collected via a regex walk of the raw
// XML text to avoid requiring a full document schema.
func parseSolutionXFile(slnxPath string, logger *slog.Logger) ([]PackageInfo, error) {
	data, err := os.ReadFile(slnxPath)
	if err != nil {
		return nil, fmt.Errorf("reading slnx %s: %w", slnxPath, err)
	}

	matches := slnxProjectRegex.FindAllStringSubmatch(string(data), -1)

	return collectProjectPackages(filepath.Dir(slnxPath), matches, slnxPath, logger)
}

// collectProjectPackages resolves each captured project path against baseDir,
// parses its package references, and returns a deduplicated list.
func collectProjectPackages(baseDir string, matches [][]string, sourceFile string, logger *slog.Logger) ([]PackageInfo, error) {
	seen := make(map[string]bool)
	var packages []PackageInfo

	// Append PathSeparator to both cleaned paths before prefix-matching. Without
	// it, a directory like /projects/foo would be incorrectly accepted as a prefix
	// of /projects/foobar, allowing traversal to sibling directories.
	cleanBase := filepath.Clean(baseDir) + string(os.PathSeparator)

	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		// Normalise separators: Windows-generated solution files use backslashes.
		// strings.ReplaceAll converts \ → / first so filepath.FromSlash can then
		// map forward slashes to the OS separator on any platform.
		normalised := strings.ReplaceAll(m[1], `\`, "/")
		absPath := filepath.Join(baseDir, filepath.FromSlash(normalised))
		if !strings.HasPrefix(filepath.Clean(absPath)+string(os.PathSeparator), cleanBase) {
			logger.Warn("Skipping project path outside solution directory",
				"path", absPath, "source", sourceFile)
			continue
		}
		pkgs, err := parseProjectFilePackages(absPath, logger)
		if err != nil {
			logger.Warn("Could not parse project file",
				"project", absPath, "source", sourceFile, "error", err)
			continue
		}
		for _, p := range pkgs {
			key := p.Name + "@" + p.Version
			if !seen[key] {
				seen[key] = true
				packages = append(packages, p)
			}
		}
	}

	return packages, nil
}
