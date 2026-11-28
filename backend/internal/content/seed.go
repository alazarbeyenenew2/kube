package content

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	"gopkg.in/yaml.v3"

	"kubelab/internal/challenge"
)

//go:embed seed/*.yaml
var seedFS embed.FS

type SeedCourse struct {
	ID          string `yaml:"id"`
	Title       string `yaml:"title"`
	Description string `yaml:"description"`
	Level       string `yaml:"level"`
	EstHours    int    `yaml:"est_hours"`
}

type SeedLesson struct {
	ID         string     `yaml:"id"`
	Title      string     `yaml:"title"`
	EstMinutes int        `yaml:"est_minutes"`
	Body       LessonBody `yaml:"body"`
}

type SeedChallenge struct {
	ID         string               `yaml:"id"`
	Title      string               `yaml:"title"`
	Definition challenge.Definition `yaml:"definition"`
}

type SeedModule struct {
	ID         string          `yaml:"id"`
	Title      string          `yaml:"title"`
	Meta       ModuleMeta      `yaml:",inline"`
	Lessons    []SeedLesson    `yaml:"lessons"`
	Challenges []SeedChallenge `yaml:"challenges"`
}

type Seed struct {
	Course  SeedCourse
	Modules []SeedModule
}

// LoadSeed parses and validates the embedded seed content. Every lesson and
// challenge goes through the same validation as admin-created content.
func LoadSeed() (*Seed, error) {
	s := &Seed{}
	raw, err := fs.ReadFile(seedFS, "seed/course.yaml")
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(raw, &s.Course); err != nil {
		return nil, fmt.Errorf("course.yaml: %w", err)
	}
	names, _ := fs.Glob(seedFS, "seed/module-*.yaml")
	sort.Strings(names)
	ids := map[string]string{}
	claim := func(id, where string) error {
		if !ValidID(id) {
			return fmt.Errorf("%s: invalid id %q", where, id)
		}
		if prev, ok := ids[id]; ok {
			return fmt.Errorf("%s: id %q already used in %s", where, id, prev)
		}
		ids[id] = where
		return nil
	}
	for _, n := range names {
		raw, err := fs.ReadFile(seedFS, n)
		if err != nil {
			return nil, err
		}
		var m SeedModule
		dec := yaml.NewDecoder(bytesReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if err := claim(m.ID, n); err != nil {
			return nil, err
		}
		if m.Meta.Planned == nil {
			m.Meta.Planned = []string{}
		}
		for i := range m.Lessons {
			l := &m.Lessons[i]
			if err := claim(l.ID, n); err != nil {
				return nil, err
			}
			if err := l.Body.Validate(); err != nil {
				return nil, fmt.Errorf("%s: lesson %s: %w", n, l.ID, err)
			}
			if l.EstMinutes == 0 {
				l.EstMinutes = 10
			}
		}
		for i := range m.Challenges {
			c := &m.Challenges[i]
			if err := claim(c.ID, n); err != nil {
				return nil, err
			}
			if err := c.Definition.Validate(); err != nil {
				return nil, fmt.Errorf("%s: challenge %s: %w", n, c.ID, err)
			}
		}
		s.Modules = append(s.Modules, m)
	}
	return s, nil
}

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
