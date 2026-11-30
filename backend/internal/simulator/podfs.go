package simulator

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// Where a file lives decides how long it survives — the core lesson of the
// storage module:
//   - the container's writable layer: lost when the container restarts
//   - an emptyDir volume: survives restarts, lost when the Pod is deleted
//   - a PersistentVolumeClaim: lives on the PersistentVolume, survives Pods

type fsTarget struct {
	files    map[string]string // the backing store
	prefix   string            // key prefix inside files ("" for volumes, the mount path is stripped)
	readOnly string            // non-empty: why writes are refused
}

// mountFor finds the volume mount that contains an absolute path.
func mountFor(ctr *Container, p string) *VolumeMount {
	var best *VolumeMount
	for i := range ctr.VolumeMounts {
		m := &ctr.VolumeMounts[i]
		mp := path.Clean(m.MountPath)
		if p == mp || strings.HasPrefix(p, mp+"/") || mp == "/" {
			if best == nil || len(mp) > len(path.Clean(best.MountPath)) {
				best = m
			}
		}
	}
	return best
}

func podVolume(p *Pod, name string) *Volume {
	for i := range p.Spec.Volumes {
		if p.Spec.Volumes[i].Name == name {
			return &p.Spec.Volumes[i]
		}
	}
	return nil
}

func (p *Pod) fs() *PodFS {
	if p.FS == nil {
		p.FS = &PodFS{}
	}
	if p.FS.EmptyDirs == nil {
		p.FS.EmptyDirs = map[string]map[string]string{}
	}
	if p.FS.Layers == nil {
		p.FS.Layers = map[string]map[string]string{}
	}
	if p.FS.LayerRestarts == nil {
		p.FS.LayerRestarts = map[string]int{}
	}
	return p.FS
}

// layer returns a container's writable layer, discarding it if the container
// has restarted since it was written.
func (c *Cluster) layer(p *Pod, ctrIdx int) map[string]string {
	fs := p.fs()
	name := p.Spec.Containers[ctrIdx].Name
	restarts := p.Status.ContainerStatuses[ctrIdx].RestartCount
	if fs.LayerRestarts[name] != restarts || fs.Layers[name] == nil {
		fs.Layers[name] = map[string]string{}
		fs.LayerRestarts[name] = restarts
	}
	return fs.Layers[name]
}

// target resolves where an absolute path inside a container is stored.
func (c *Cluster) target(p *Pod, ctrIdx int, abs string) fsTarget {
	ctr := &p.Spec.Containers[ctrIdx]
	m := mountFor(ctr, abs)
	layer := func() fsTarget {
		t := fsTarget{files: c.layer(p, ctrIdx)}
		if readOnlyRoot(ctr) {
			t.readOnly = "Read-only file system (securityContext.readOnlyRootFilesystem is true; write to a mounted volume instead)"
		}
		return t
	}
	if m == nil {
		return layer()
	}
	v := podVolume(p, m.Name)
	t := fsTarget{prefix: path.Clean(m.MountPath)}
	switch {
	case v == nil:
		return layer()
	case v.ConfigMap != nil || v.Secret != nil:
		t.files = map[string]string{}
		t.readOnly = "Read-only file system (ConfigMap and Secret volumes are always read-only)"
	case v.PersistentVolumeClaim != nil:
		pv := c.BoundVolume(c.PVC(p.Metadata.Namespace, v.PersistentVolumeClaim.ClaimName))
		if pv == nil {
			t.files = map[string]string{}
			t.readOnly = "volume is not mounted"
			break
		}
		if pv.Data == nil {
			pv.Data = map[string]string{}
		}
		t.files = pv.Data
		if v.PersistentVolumeClaim.ReadOnly {
			t.readOnly = "Read-only file system (persistentVolumeClaim.readOnly is true)"
		}
	default: // emptyDir
		fs := p.fs()
		if fs.EmptyDirs[v.Name] == nil {
			fs.EmptyDirs[v.Name] = map[string]string{}
		}
		t.files = fs.EmptyDirs[v.Name]
	}
	if m.ReadOnly && t.readOnly == "" {
		t.readOnly = "Read-only file system (the volumeMount has readOnly: true)"
	}
	return t
}

func (t fsTarget) key(abs string) string {
	if t.prefix == "" {
		return abs
	}
	return strings.TrimPrefix(strings.TrimPrefix(abs, t.prefix), "/")
}

func absPath(p string) string {
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

func (c *Cluster) writeFile(p *Pod, ctrIdx int, file, content string, appendMode bool) error {
	abs := absPath(file)
	t := c.target(p, ctrIdx, abs)
	if t.readOnly != "" {
		return errf("sh: can't create %s: %s\ncommand terminated with exit code 1", file, t.readOnly)
	}
	k := t.key(abs)
	if k == "" {
		return errf("sh: can't create %s: Is a directory\ncommand terminated with exit code 1", file)
	}
	if _, isDir := c.visibleFiles(p, ctrIdx)[abs+"/"]; isDir {
		return errf("sh: can't create %s: Is a directory\ncommand terminated with exit code 1", file)
	}
	if len(t.files) >= 200 {
		return errf("sh: write error: No space left on device (the lab allows 200 files per volume)")
	}
	if len(content) > 4096 {
		return errf("sh: write error: File too large (the lab allows 4 KiB per file)")
	}
	if appendMode {
		t.files[k] += content
	} else {
		t.files[k] = content
	}
	return nil
}

func (c *Cluster) removeFile(p *Pod, ctrIdx int, file string, recursive bool) error {
	abs := absPath(file)
	t := c.target(p, ctrIdx, abs)
	if t.readOnly != "" {
		return errf("rm: can't remove '%s': %s\ncommand terminated with exit code 1", file, t.readOnly)
	}
	k := t.key(abs)
	if _, ok := t.files[k]; ok && !strings.HasSuffix(k, "/") {
		delete(t.files, k)
		return nil
	}
	found := false
	for f := range t.files {
		if k == "" || f == k+"/" || strings.HasPrefix(f, k+"/") {
			if !recursive {
				return errf("rm: can't remove '%s': Is a directory\ncommand terminated with exit code 1", file)
			}
			delete(t.files, f)
			found = true
		}
	}
	if !found {
		return errf("rm: can't remove '%s': No such file or directory\ncommand terminated with exit code 1", file)
	}
	return nil
}

func (c *Cluster) makeDir(p *Pod, ctrIdx int, dir string) error {
	abs := absPath(dir)
	t := c.target(p, ctrIdx, abs)
	if t.readOnly != "" {
		return errf("mkdir: can't create directory '%s': %s\ncommand terminated with exit code 1", dir, t.readOnly)
	}
	if k := t.key(abs); k != "" {
		t.files[k+"/"] = ""
	}
	return nil
}

// visibleFiles returns every file a container sees: path -> content. Paths
// ending in "/" are (possibly empty) directories.
func (c *Cluster) visibleFiles(p *Pod, ctrIdx int) map[string]string {
	ctr := &p.Spec.Containers[ctrIdx]
	files := map[string]string{}
	for k, v := range c.layer(p, ctrIdx) {
		if mountFor(ctr, strings.TrimSuffix(k, "/")) == nil {
			files[k] = v
		}
	}
	for _, m := range ctr.VolumeMounts {
		mp := path.Clean(m.MountPath)
		files[mp+"/"] = ""
		t := c.target(p, ctrIdx, mp)
		if t.files == nil {
			continue
		}
		for k, v := range t.files {
			files[path.Join(mp, k)+map[bool]string{true: "/", false: ""}[strings.HasSuffix(k, "/")]] = v
		}
	}
	for k, v := range c.mountedFiles(p, ctr) {
		files[k] = v
	}
	return files
}

// execDF prints the filesystems mounted in a container.
func (c *Cluster) execDF(p *Pod, ctrIdx int) string {
	ctr := &p.Spec.Containers[ctrIdx]
	rows := [][]string{{"overlay", "19.5G", "4.1G", "15.4G", "21%", "/"}, {"tmpfs", "64.0M", "0", "64.0M", "0%", "/dev"}}
	mounts := append([]VolumeMount{}, ctr.VolumeMounts...)
	sort.Slice(mounts, func(i, j int) bool { return mounts[i].MountPath < mounts[j].MountPath })
	for _, m := range mounts {
		v := podVolume(p, m.Name)
		if v == nil {
			continue
		}
		mp := path.Clean(m.MountPath)
		used := 0
		t := c.target(p, ctrIdx, mp)
		for _, f := range t.files {
			used += len(f)
		}
		usedStr := fmt.Sprintf("%.1fK", float64(used)/1024+4)
		switch {
		case v.PersistentVolumeClaim != nil:
			pv := c.BoundVolume(c.PVC(p.Metadata.Namespace, v.PersistentVolumeClaim.ClaimName))
			if pv == nil {
				continue
			}
			size := humanBytes(storageBytes(pv.Spec.Capacity))
			rows = append(rows, []string{pv.Spec.HostPath, size, usedStr, size, "1%", mp})
		case v.ConfigMap != nil || v.Secret != nil:
			rows = append(rows, []string{"tmpfs", "7.6G", "12.0K", "7.6G", "0%", mp})
		default:
			rows = append(rows, []string{"/dev/sda1", "19.5G", "4.1G", "15.4G", "21%", mp})
		}
	}
	return table([]string{"Filesystem", "Size", "Used", "Available", "Use%", "Mounted on"}, rows, false)
}

func humanBytes(b int64) string {
	switch {
	case b >= 1<<40:
		return fmt.Sprintf("%.1fT", float64(b)/(1<<40))
	case b >= 1<<30:
		return fmt.Sprintf("%.1fG", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1fM", float64(b)/(1<<20))
	}
	return fmt.Sprintf("%.1fK", float64(b)/(1<<10))
}

// splitShell splits a `sh -c` script into commands joined by && or ;, and
// extracts a trailing > / >> redirection from each. Quotes are respected.
type shellStep struct {
	cmd      string
	redirect string // "", ">" or ">>"
	target   string
	andThen  bool // run only if the previous step succeeded
}

func splitShell(script string) ([]shellStep, error) {
	steps := []shellStep{}
	var cur strings.Builder
	var quote rune
	andThen := false
	flush := func(next bool) error {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		if s == "" {
			return fmt.Errorf("syntax error: empty command")
		}
		step := shellStep{cmd: s, andThen: andThen}
		andThen = next
		if i := unquotedIndex(s, '>'); i >= 0 {
			step.cmd = strings.TrimSpace(s[:i])
			rest := s[i+1:]
			step.redirect = ">"
			if strings.HasPrefix(rest, ">") {
				step.redirect, rest = ">>", rest[1:]
			}
			step.target = strings.Trim(strings.TrimSpace(rest), `"'`)
			if step.target == "" || strings.ContainsAny(step.target, " <>") {
				return fmt.Errorf("syntax error near redirection")
			}
		}
		steps = append(steps, step)
		return nil
	}
	rs := []rune(script)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			quote = r
			cur.WriteRune(r)
		case r == '&' && i+1 < len(rs) && rs[i+1] == '&':
			if err := flush(true); err != nil {
				return nil, err
			}
			i++
		case r == ';':
			if err := flush(false); err != nil {
				return nil, err
			}
		case r == '|' || r == '<' || r == '`' || r == '&':
			return nil, fmt.Errorf("%q is not supported in the simulated shell (supported: &&, ;, > and >>)", string(r))
		default:
			cur.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated quote")
	}
	if strings.TrimSpace(cur.String()) != "" || len(steps) == 0 {
		if err := flush(false); err != nil {
			return nil, err
		}
	}
	return steps, nil
}

func unquotedIndex(s string, target rune) int {
	var quote rune
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
		case r == target:
			return i
		}
	}
	return -1
}

// expandVars substitutes $NAME and ${NAME} outside single quotes.
func expandVars(s string, env map[string]string) string {
	var out strings.Builder
	inSingle := false
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		if r == '\'' {
			inSingle = !inSingle
		}
		if r != '$' || inSingle || i+1 >= len(rs) {
			out.WriteRune(r)
			continue
		}
		j := i + 1
		braced := rs[j] == '{'
		if braced {
			j++
		}
		start := j
		for j < len(rs) && (rs[j] == '_' || rs[j] >= 'A' && rs[j] <= 'Z' || rs[j] >= 'a' && rs[j] <= 'z' || rs[j] >= '0' && rs[j] <= '9') {
			j++
		}
		if j == start {
			out.WriteRune(r)
			continue
		}
		out.WriteString(env[string(rs[start:j])])
		if braced && j < len(rs) && rs[j] == '}' {
			j++
		}
		i = j - 1
	}
	return out.String()
}
