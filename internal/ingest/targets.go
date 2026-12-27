package ingest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/configtheworld/media-digest/internal/mediafs"
)

// Quick upload targets (lockdown mode). When DATA_DIR/quick-targets.yaml
// exists, Quick upload no longer offers free browsing of MEDIA_ROOT: the
// client chooses one of the configured targets by NAME, the server maps it
// to the real path, and every path shown back to the client (plan titles,
// batch views, history) is rewritten to the display name. Without the file
// the app behaves exactly as before.

// QuickTarget is one configured destination.
type QuickTarget struct {
	Name string `yaml:"name"`
	Path string `yaml:"path"` // relative to MEDIA_ROOT, or an UPLOAD_ROOT name
}

type quickTargetsFile struct {
	Targets []QuickTarget `yaml:"targets"`
}

// QuickTargets is the loaded and validated configuration.
type QuickTargets struct {
	ByName map[string]string // display name -> path
	ByPath map[string]string // path -> display name
	names  []string          // sorted, for the dropdown
}

// Names returns the sorted display names.
func (qt *QuickTargets) Names() []string { return append([]string(nil), qt.names...) }

// LoadQuickTargets reads the configuration; locked is false when no file
// exists (free browsing). A broken file is an error, never silently ignored.
func (s *Service) LoadQuickTargets() (qt *QuickTargets, locked bool, err error) {
	data, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "quick-targets.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var f quickTargetsFile
	if err := yaml.Unmarshal(data, &f); err != nil {
		return nil, true, invalid("invalid_quick_targets", err.Error())
	}
	if len(f.Targets) == 0 {
		return nil, true, invalid("no_quick_targets", "")
	}
	qt = &QuickTargets{ByName: map[string]string{}, ByPath: map[string]string{}}
	for _, t := range f.Targets {
		name, p := strings.TrimSpace(t.Name), strings.TrimSpace(t.Path)
		if name == "" || len(name) > 64 {
			return nil, true, invalid("invalid_quick_target_name", name)
		}
		if err := mediafs.CheckRel(p); err != nil { // rejects "", "..", absolute, backslashes
			return nil, true, invalid("invalid_quick_target_path", name)
		}
		for _, seg := range strings.Split(p, "/") { // staging, trash and hidden dirs stay unreachable
			if strings.HasPrefix(seg, ".") {
				return nil, true, invalid("invalid_quick_target_path", name)
			}
		}
		if _, dup := qt.ByName[name]; dup {
			return nil, true, invalid("duplicate_quick_target", name)
		}
		if _, dup := qt.ByPath[p]; dup {
			return nil, true, invalid("duplicate_quick_target_path", p)
		}
		qt.ByName[name] = p
		qt.ByPath[p] = name
		qt.names = append(qt.names, name)
	}
	sort.Strings(qt.names)
	return qt, true, nil
}

// Display rewrites a path so that every configured target path it contains
// is replaced by the target's display name. Item destinations begin with the
// target path; trash paths embed it after the stamp. Unknown paths (movie
// and TV batches, non-configured folders) are returned unchanged.
func (qt *QuickTargets) Display(p string) string {
	for path, name := range qt.ByPath {
		switch {
		case p == path:
			p = name
		case strings.HasPrefix(p, path+"/"):
			p = name + p[len(path):]
		case strings.Contains(p, "/"+path+"/"):
			if i := strings.Index(p, "/"+path+"/"); i >= 0 {
				p = p[:i+1] + name + p[i+1+len(path):]
			}
		}
	}
	return p
}

// QuickPlanView returns a display-safe copy of a quick plan: target paths in
// the title and per-item destinations are replaced with their display names.
func (s *Service) QuickPlanView(plan *Plan) *Plan {
	qt, locked, err := s.LoadQuickTargets()
	if err != nil || !locked {
		return plan
	}
	cp := *plan
	cp.Title = qt.Display(plan.Title)
	cp.Items = append([]PlannedItem(nil), plan.Items...)
	for i := range cp.Items {
		cp.Items[i].Path = qt.Display(cp.Items[i].Path)
	}
	return &cp
}
