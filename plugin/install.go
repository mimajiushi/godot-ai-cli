package plugin

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// addonsRelPath is the plugin's location inside a Godot project, relative
// to the project root. Slash-separated; converted per-OS at use.
const addonsRelPath = "addons/godot_ai"

// InstallResult reports what one install/upgrade did.
type InstallResult struct {
	// Installed is true when files were (re)written by this call.
	Installed bool
	// Upgraded is true when an existing addon carried a different version.
	Upgraded bool
	// Version is the version now on disk.
	Version string
	// PreviousVersion is the version found before the call ("" if none).
	PreviousVersion string
	// Path is the absolute addon directory.
	Path string
	// Enabled is true when project.godot lists godot_ai as enabled.
	Enabled bool
}

// addonDir returns the addon directory for a project.
func addonDir(projectDir string) string {
	return filepath.Join(projectDir, "addons", "godot_ai")
}

// Install extracts the embedded godot_ai tree into
// <projectDir>/addons/godot_ai. It overwrites file contents but NEVER
// deletes the target directory itself (it may be a junction/symlink in dev
// setups) and never deletes extra user files inside it.
//
// Known limitation: because nothing is ever deleted, an upgrade does not
// remove files that a newer plugin version dropped — a stale .gd with a
// colliding class_name could break an upgraded project.
//
// Files are written in installPlan order — plugin.cfg LAST. Invariant:
// InstalledVersion keys off plugin.cfg, so a kill mid-extract must never
// leave a version-matching descriptor without the full file tree behind it.
func Install(projectDir string) (InstallResult, error) {
	previous, _ := InstalledVersion(projectDir)
	dest := addonDir(projectDir)

	plan, err := installPlan()
	if err != nil {
		return InstallResult{}, fmt.Errorf("install plugin into %s: %w", dest, err)
	}
	for _, path := range plan {
		// embed paths are slash-separated; make the relative part native.
		rel := strings.TrimPrefix(path, "godot_ai/")
		target := filepath.Join(dest, filepath.FromSlash(rel))
		data, err := FS.ReadFile(path)
		if err != nil {
			return InstallResult{}, fmt.Errorf("install plugin into %s: %w", dest, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return InstallResult{}, fmt.Errorf("install plugin into %s: %w", dest, err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return InstallResult{}, fmt.Errorf("install plugin into %s: %w", dest, err)
		}
	}

	// 上游 v4 自带编辑器内自更新器，会在 addons/godot_ai/.godot_ai_update/
	// 留暂存/回滚标记；fork 里自更新器恒不构建，但 3.2.x→4.1.0 跨越升级的
	// 项目可能残留该目录——残留的 pending 标记会让上游 barrier 逻辑
	// （verify_after_restart）误判。安装即权威落盘，顺手清掉。
	if stale := filepath.Join(dest, ".godot_ai_update"); dirExists(stale) {
		_ = os.RemoveAll(stale) // best-effort：清不动不阻塞安装
	}

	version := PluginVersion()
	return InstallResult{
		Installed:       true,
		Upgraded:        previous != "" && previous != version,
		Version:         version,
		PreviousVersion: previous,
		Path:            dest,
	}, nil
}

// dirExists 判断路径存在且是目录（软链/联接点按目标判定）。
func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// installPlan lists every embedded plugin file in write order with
// plugin.cfg LAST (see Install for the invariant).
func installPlan() ([]string, error) {
	var files, descriptors []string
	err := fs.WalkDir(FS, "godot_ai", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(path, "/plugin.cfg") {
			descriptors = append(descriptors, path)
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return append(files, descriptors...), nil
}

// InstalledVersion reads the version of the addon currently installed in
// the project. It returns "" (with the read error) when not installed.
func InstalledVersion(projectDir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(addonDir(projectDir), "plugin.cfg"))
	if err != nil {
		return "", err
	}
	if v := ParseVersion(data); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("no version line in %s", filepath.Join(addonDir(projectDir), "plugin.cfg"))
}

// enabledArrayPattern matches the enabled=PackedStringArray(...) line Godot
// writes inside [editor_plugins] (single-line form).
var enabledArrayPattern = regexp.MustCompile(`enabled=PackedStringArray\(([^)]*)\)`)

// Enable ensures project.godot enables the godot_ai editor plugin. It
// preserves all other content byte-for-byte and reports whether the file
// changed.
func Enable(projectDir string) (changed bool, err error) {
	path := filepath.Join(projectDir, "project.godot")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	newContent, changed := enableContent(string(data))
	if !changed {
		return false, nil
	}
	return true, writeProjectGodot(path, newContent)
}

// EnableDecision is the read-only half of Enable: it reports whether
// project.godot would need the godot_ai entry added, without writing
// anything. `launch --dry-run` / `plugin status` preview through this, so the
// preview and the write can never diverge (both call enableContent).
func EnableDecision(projectDir string) (bool, error) {
	path := filepath.Join(projectDir, "project.godot")
	data, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", path, err)
	}
	_, changed := enableContent(string(data))
	return changed, nil
}

// enableContent is the pure core of Enable: it returns the project.godot
// content that enables godot_ai (plus whether it differs from the input).
// The file's line-ending style is matched for any lines we add.
func enableContent(content string) (string, bool) {
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}

	header := "[editor_plugins]"
	headerIdx := strings.Index(content, header)
	if headerIdx < 0 {
		// No section yet: append one at the end, Godot-style (blank line
		// between the header and its keys, trailing newline).
		var b strings.Builder
		b.WriteString(content)
		if len(content) > 0 && !strings.HasSuffix(content, "\n") {
			b.WriteString(nl)
		}
		b.WriteString(header + nl + nl + `enabled=PackedStringArray("godot_ai")` + nl)
		return b.String(), true
	}

	// Section exists: it ends at the next section header or EOF.
	sectionStart := headerIdx + len(header)
	sectionEnd := len(content)
	if next := strings.Index(content[sectionStart:], "\n["); next >= 0 {
		sectionEnd = sectionStart + next + 1
	}
	section := content[headerIdx:sectionEnd]

	if match := enabledArrayPattern.FindStringSubmatch(section); match != nil {
		// 已启用判定同时认上游 v4 / Godot 4.4+ 标准路径项（带闭合引号的完整元素路径），
		// 避免在已是路径形式的工程里重复追加 "godot_ai" 造成引擎启动重复插件 ERROR。
		if strings.Contains(match[1], `"godot_ai"`) || strings.Contains(match[1], `"res://addons/godot_ai/plugin.cfg"`) {
			return content, false // already enabled
		}
		// Append godot_ai to the existing array, keeping the other entries.
		args := strings.TrimSpace(match[1])
		if args != "" {
			args += ", "
		}
		args += `"godot_ai"`
		newSection := strings.Replace(section, match[0],
			"enabled=PackedStringArray("+args+")", 1)
		return content[:headerIdx] + newSection + content[sectionEnd:], true
	}

	// Section without an enabled key: add one right after the header line.
	headerLineEnd := strings.Index(content[headerIdx:], "\n")
	if headerLineEnd < 0 {
		headerLineEnd = len(content) - headerIdx
	}
	insertAt := headerIdx + headerLineEnd + 1
	return content[:insertAt] + nl + `enabled=PackedStringArray("godot_ai")` + nl + content[insertAt:], true
}

// writeProjectGodot atomically replaces project.godot: write a temp file
// in the same directory, then rename over the original, so a crash
// mid-write never leaves a truncated project file. The original file's
// permission bits are preserved.
func writeProjectGodot(path, content string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".project.godot-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// Leftover cleanup on any failure path; a no-op after a successful
	// rename (the temp name no longer exists).
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(info.Mode()); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// EnsureInstalled installs or upgrades the plugin when missing or stale,
// then enables it in project.godot.
func EnsureInstalled(projectDir string) (InstallResult, error) {
	previous, err := InstalledVersion(projectDir)
	var result InstallResult
	switch {
	case err != nil:
		// Not installed (or unreadable plugin.cfg): fresh install.
		result, err = Install(projectDir)
	case previous != PluginVersion():
		result, err = Install(projectDir) // version mismatch: upgrade
	default:
		result = InstallResult{
			Installed:       false,
			Upgraded:        false,
			Version:         PluginVersion(),
			PreviousVersion: previous,
			Path:            addonDir(projectDir),
		}
	}
	if err != nil {
		return InstallResult{}, err
	}
	enabled, err := Enable(projectDir)
	if err != nil {
		return result, err
	}
	// enabled==true means we just changed the file; either way the plugin
	// is enabled after this call.
	result.Enabled = true
	_ = enabled
	return result, nil
}
