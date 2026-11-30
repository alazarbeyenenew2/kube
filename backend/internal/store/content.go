package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"kubelab/internal/challenge"
	"kubelab/internal/content"
)

type Course struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Level       string    `json:"level"`
	EstHours    int       `json:"est_hours"`
	Published   bool      `json:"published"`
	Position    int       `json:"position"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Module struct {
	ID       string `json:"id"`
	CourseID string `json:"course_id"`
	Position int    `json:"position"`
	Title    string `json:"title"`
	content.ModuleMeta
	Published bool      `json:"published"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Lesson struct {
	ID         string             `json:"id"`
	ModuleID   string             `json:"module_id"`
	Position   int                `json:"position"`
	Title      string             `json:"title"`
	EstMinutes int                `json:"est_minutes"`
	Body       content.LessonBody `json:"body"`
	Published  bool               `json:"published"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

type Challenge struct {
	ID        string               `json:"id"`
	ModuleID  string               `json:"module_id"`
	Position  int                  `json:"position"`
	Title     string               `json:"title"`
	Def       challenge.Definition `json:"definition"`
	Published bool                 `json:"published"`
	UpdatedAt time.Time            `json:"updated_at"`
}

// Tree is the full content tree, ordered by position.
type Tree struct {
	Courses    []Course
	Modules    []Module
	Lessons    []Lesson
	Challenges []Challenge
}

// LoadTree reads all content. The course is small (tens of rows), so the
// whole tree is loaded per request rather than cached; this keeps admin
// edits immediately visible and avoids cache invalidation bugs.
func (s *Store) LoadTree(ctx context.Context) (*Tree, error) {
	t := &Tree{}
	rows, err := s.DB.Query(ctx, `SELECT id, title, description, level, est_hours, published, position, updated_at FROM courses ORDER BY position, id`)
	if err != nil {
		return nil, err
	}
	if t.Courses, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Course, error) {
		var c Course
		err := r.Scan(&c.ID, &c.Title, &c.Description, &c.Level, &c.EstHours, &c.Published, &c.Position, &c.UpdatedAt)
		return c, err
	}); err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT id, course_id, position, title, goal, summary, coming_soon, planned, published, updated_at FROM modules ORDER BY course_id, position, id`)
	if err != nil {
		return nil, err
	}
	if t.Modules, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Module, error) {
		var m Module
		err := r.Scan(&m.ID, &m.CourseID, &m.Position, &m.Title, &m.Goal, &m.Summary, &m.ComingSoon, &m.Planned, &m.Published, &m.UpdatedAt)
		if m.Planned == nil {
			m.Planned = []string{}
		}
		return m, err
	}); err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT id, module_id, position, title, est_minutes, body, published, updated_at FROM lessons ORDER BY module_id, position, id`)
	if err != nil {
		return nil, err
	}
	if t.Lessons, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Lesson, error) {
		var l Lesson
		var body []byte
		if err := r.Scan(&l.ID, &l.ModuleID, &l.Position, &l.Title, &l.EstMinutes, &body, &l.Published, &l.UpdatedAt); err != nil {
			return l, err
		}
		return l, json.Unmarshal(body, &l.Body)
	}); err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT id, module_id, position, title, body, published, updated_at FROM challenges ORDER BY module_id, position, id`)
	if err != nil {
		return nil, err
	}
	if t.Challenges, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Challenge, error) {
		var c Challenge
		var body []byte
		if err := r.Scan(&c.ID, &c.ModuleID, &c.Position, &c.Title, &body, &c.Published, &c.UpdatedAt); err != nil {
			return c, err
		}
		return c, json.Unmarshal(body, &c.Def)
	}); err != nil {
		return nil, err
	}
	return t, nil
}

// ---- admin writes ---------------------------------------------------------------

func execOne(ctx context.Context, s *Store, sql string, args ...any) error {
	t, err := s.DB.Exec(ctx, sql, args...)
	if err != nil {
		if isUnique(err) {
			return ErrDuplicate
		}
		return err
	}
	if t.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateCourse(ctx context.Context, c Course) error {
	return execOne(ctx, s, `INSERT INTO courses (id, title, description, level, est_hours, published, position) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		c.ID, c.Title, c.Description, c.Level, c.EstHours, c.Published, c.Position)
}

func (s *Store) UpdateCourse(ctx context.Context, c Course) error {
	return execOne(ctx, s, `UPDATE courses SET title=$2, description=$3, level=$4, est_hours=$5, updated_at=now() WHERE id=$1`,
		c.ID, c.Title, c.Description, c.Level, c.EstHours)
}

func nextPos(ctx context.Context, s *Store, table, parentCol, parent string) (int, error) {
	var p int
	err := s.DB.QueryRow(ctx, fmt.Sprintf(`SELECT COALESCE(MAX(position)+1, 0) FROM %s WHERE %s=$1`, table, parentCol), parent).Scan(&p)
	return p, err
}

func (s *Store) CreateModule(ctx context.Context, m Module) error {
	pos, err := nextPos(ctx, s, "modules", "course_id", m.CourseID)
	if err != nil {
		return err
	}
	planned, _ := json.Marshal(m.Planned)
	return execOne(ctx, s, `INSERT INTO modules (id, course_id, position, title, goal, summary, coming_soon, planned, published) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,false)`,
		m.ID, m.CourseID, pos, m.Title, m.Goal, m.Summary, m.ComingSoon, planned)
}

func (s *Store) UpdateModule(ctx context.Context, m Module) error {
	planned, _ := json.Marshal(m.Planned)
	return execOne(ctx, s, `UPDATE modules SET title=$2, goal=$3, summary=$4, coming_soon=$5, planned=$6, updated_at=now() WHERE id=$1`,
		m.ID, m.Title, m.Goal, m.Summary, m.ComingSoon, planned)
}

func (s *Store) CreateLesson(ctx context.Context, l Lesson) error {
	pos, err := nextPos(ctx, s, "lessons", "module_id", l.ModuleID)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(l.Body)
	return execOne(ctx, s, `INSERT INTO lessons (id, module_id, position, title, est_minutes, body, published) VALUES ($1,$2,$3,$4,$5,$6,false)`,
		l.ID, l.ModuleID, pos, l.Title, l.EstMinutes, body)
}

func (s *Store) UpdateLesson(ctx context.Context, l Lesson) error {
	body, _ := json.Marshal(l.Body)
	return execOne(ctx, s, `UPDATE lessons SET title=$2, est_minutes=$3, body=$4, updated_at=now() WHERE id=$1`, l.ID, l.Title, l.EstMinutes, body)
}

func (s *Store) CreateChallenge(ctx context.Context, c Challenge) error {
	pos, err := nextPos(ctx, s, "challenges", "module_id", c.ModuleID)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(c.Def)
	return execOne(ctx, s, `INSERT INTO challenges (id, module_id, position, title, body, published) VALUES ($1,$2,$3,$4,$5,false)`,
		c.ID, c.ModuleID, pos, c.Title, body)
}

func (s *Store) UpdateChallenge(ctx context.Context, c Challenge) error {
	body, _ := json.Marshal(c.Def)
	return execOne(ctx, s, `UPDATE challenges SET title=$2, body=$3, updated_at=now() WHERE id=$1`, c.ID, c.Title, body)
}

// table maps a content kind to its table; kind is validated by callers but
// the map is the only source of table names, so SQL stays injection-free.
var table = map[string]string{"course": "courses", "module": "modules", "lesson": "lessons", "challenge": "challenges"}
var parentCol = map[string]string{"module": "course_id", "lesson": "module_id", "challenge": "module_id"}

func (s *Store) SetPublished(ctx context.Context, kind, id string, published bool) error {
	t, ok := table[kind]
	if !ok {
		return ErrNotFound
	}
	return execOne(ctx, s, fmt.Sprintf(`UPDATE %s SET published=$2, updated_at=now() WHERE id=$1`, t), id, published)
}

func (s *Store) DeleteContent(ctx context.Context, kind, id string) error {
	t, ok := table[kind]
	if !ok {
		return ErrNotFound
	}
	return execOne(ctx, s, fmt.Sprintf(`DELETE FROM %s WHERE id=$1`, t), id)
}

// Reorder sets positions 0..n-1 in the given order. All ids must share the
// same parent.
func (s *Store) Reorder(ctx context.Context, kind string, ids []string) error {
	t, ok := table[kind]
	if !ok || kind == "course" {
		return ErrNotFound
	}
	pc := parentCol[kind]
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var parents []string
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE id = ANY($1)`, pc, t), ids)
	if err != nil {
		return err
	}
	if parents, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return err
	}
	if len(parents) != 1 {
		return fmt.Errorf("%w: items must exist and share one parent", ErrNotFound)
	}
	var count int
	if err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s=$1`, t, pc), parents[0]).Scan(&count); err != nil {
		return err
	}
	if count != len(ids) {
		return fmt.Errorf("%w: list every sibling exactly once (%d expected)", ErrNotFound, count)
	}
	for i, id := range ids {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`UPDATE %s SET position=$2, updated_at=now() WHERE id=$1`, t), id, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ---- seeding ----------------------------------------------------------------------

// SeedIfEmpty inserts the seed course when no course exists yet. Admin edits
// are never overwritten by later restarts.
func (s *Store) SeedIfEmpty(ctx context.Context, seed *content.Seed) (bool, error) {
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM courses`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	c := seed.Course
	if _, err := tx.Exec(ctx, `INSERT INTO courses (id, title, description, level, est_hours, published, position) VALUES ($1,$2,$3,$4,$5,true,0)`,
		c.ID, c.Title, c.Description, c.Level, c.EstHours); err != nil {
		return false, err
	}
	for mi, m := range seed.Modules {
		planned, _ := json.Marshal(m.Meta.Planned)
		if _, err := tx.Exec(ctx, `INSERT INTO modules (id, course_id, position, title, goal, summary, coming_soon, planned, published) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,true)`,
			m.ID, c.ID, mi, m.Title, m.Meta.Goal, m.Meta.Summary, m.Meta.ComingSoon, planned); err != nil {
			return false, fmt.Errorf("module %s: %w", m.ID, err)
		}
		for li, l := range m.Lessons {
			body, _ := json.Marshal(l.Body)
			if _, err := tx.Exec(ctx, `INSERT INTO lessons (id, module_id, position, title, est_minutes, body, published) VALUES ($1,$2,$3,$4,$5,$6,true)`,
				l.ID, m.ID, li, l.Title, l.EstMinutes, body); err != nil {
				return false, fmt.Errorf("lesson %s: %w", l.ID, err)
			}
		}
		for ci, ch := range m.Challenges {
			body, _ := json.Marshal(ch.Definition)
			if _, err := tx.Exec(ctx, `INSERT INTO challenges (id, module_id, position, title, body, published) VALUES ($1,$2,$3,$4,$5,true)`,
				ch.ID, m.ID, ci, ch.Title, body); err != nil {
				return false, fmt.Errorf("challenge %s: %w", ch.ID, err)
			}
		}
	}
	return true, tx.Commit(ctx)
}

// SeedNewModules fills in modules that the database still holds as empty
// "coming soon" placeholders but that the embedded seed now ships in full, so
// new course content reaches installs that were seeded by an older release.
// A module an admin has added content to, published content in, marked as
// available, or deleted is never touched; existing titles and summaries are
// kept. It returns the IDs of the modules it filled.
func (s *Store) SeedNewModules(ctx context.Context, seed *content.Seed) ([]string, error) {
	filled := []string{}
	for _, m := range seed.Modules {
		if m.Meta.ComingSoon || len(m.Lessons)+len(m.Challenges) == 0 {
			continue
		}
		ok, err := s.fillPlaceholder(ctx, m)
		if err != nil {
			return filled, fmt.Errorf("module %s: %w", m.ID, err)
		}
		if ok {
			filled = append(filled, m.ID)
		}
	}
	return filled, nil
}

func (s *Store) fillPlaceholder(ctx context.Context, m content.SeedModule) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var comingSoon bool
	// Lock the row so concurrent starts (several replicas) fill it only once.
	err = tx.QueryRow(ctx, `SELECT coming_soon FROM modules WHERE id=$1 FOR UPDATE`, m.ID).Scan(&comingSoon)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var items int
	if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM lessons WHERE module_id=$1) + (SELECT count(*) FROM challenges WHERE module_id=$1)`, m.ID).Scan(&items); err != nil {
		return false, err
	}
	if !comingSoon || items > 0 {
		return false, nil
	}
	planned, _ := json.Marshal(m.Meta.Planned)
	if _, err := tx.Exec(ctx, `UPDATE modules SET coming_soon=false, planned=$2, updated_at=now() WHERE id=$1`, m.ID, planned); err != nil {
		return false, err
	}
	for li, l := range m.Lessons {
		body, _ := json.Marshal(l.Body)
		// An ID already used elsewhere (e.g. by an admin) wins over the seed.
		if _, err := tx.Exec(ctx, `INSERT INTO lessons (id, module_id, position, title, est_minutes, body, published) VALUES ($1,$2,$3,$4,$5,$6,true) ON CONFLICT (id) DO NOTHING`,
			l.ID, m.ID, li, l.Title, l.EstMinutes, body); err != nil {
			return false, fmt.Errorf("lesson %s: %w", l.ID, err)
		}
	}
	for ci, ch := range m.Challenges {
		body, _ := json.Marshal(ch.Definition)
		if _, err := tx.Exec(ctx, `INSERT INTO challenges (id, module_id, position, title, body, published) VALUES ($1,$2,$3,$4,$5,true) ON CONFLICT (id) DO NOTHING`,
			ch.ID, m.ID, ci, ch.Title, body); err != nil {
			return false, fmt.Errorf("challenge %s: %w", ch.ID, err)
		}
	}
	return true, tx.Commit(ctx)
}
