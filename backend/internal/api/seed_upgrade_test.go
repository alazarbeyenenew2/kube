package api

import (
	"context"
	"testing"

	"kubelab/internal/content"
)

// A database seeded by an older release holds new modules as empty "coming
// soon" placeholders. SeedNewModules must fill those in, exactly once, and
// leave modules with content alone. The test uses its own module IDs so it
// never changes real course content.
func TestSeedFillsPlaceholderModules(t *testing.T) {
	_, st := setup(t)
	ctx := context.Background()
	full, err := content.LoadSeed()
	if err != nil {
		t.Fatal(err)
	}
	var courseID string
	if err := st.DB.QueryRow(ctx, `SELECT id FROM courses ORDER BY position LIMIT 1`).Scan(&courseID); err != nil {
		t.Fatal(err)
	}
	const placeholder, edited = "zz-upgrade-placeholder", "zz-upgrade-edited"
	cleanup := func() {
		_, _ = st.DB.Exec(ctx, `DELETE FROM modules WHERE id = ANY($1)`, []string{placeholder, edited})
	}
	cleanup()
	t.Cleanup(cleanup)
	for i, id := range []string{placeholder, edited} {
		if _, err := st.DB.Exec(ctx, `INSERT INTO modules (id, course_id, position, title, coming_soon, published) VALUES ($1,$2,$3,'Placeholder',true,true)`, id, courseID, 900+i); err != nil {
			t.Fatal(err)
		}
	}
	// An admin already started writing the second module.
	if _, err := st.DB.Exec(ctx, `INSERT INTO lessons (id, module_id, position, title, body, published) VALUES ('zz-upgrade-admin-lesson',$1,0,'Draft','{}',false)`, edited); err != nil {
		t.Fatal(err)
	}

	src := full.Modules[0]
	mod := func(id, prefix string) content.SeedModule {
		m := content.SeedModule{ID: id, Title: "New module", Meta: src.Meta}
		m.Meta.ComingSoon = false
		l := src.Lessons[0]
		l.ID = prefix + "-lesson"
		m.Lessons = []content.SeedLesson{l}
		ch := src.Challenges[0]
		ch.ID = prefix + "-challenge"
		m.Challenges = []content.SeedChallenge{ch}
		return m
	}
	seed := &content.Seed{Course: full.Course, Modules: []content.SeedModule{mod(placeholder, "zz-p"), mod(edited, "zz-e"), mod("zz-upgrade-missing", "zz-m")}}

	filled, err := st.SeedNewModules(ctx, seed)
	if err != nil {
		t.Fatal(err)
	}
	if len(filled) != 1 || filled[0] != placeholder {
		t.Fatalf("filled %v, want only %s", filled, placeholder)
	}
	var comingSoon bool
	var title string
	var lessons, challenges int
	_ = st.DB.QueryRow(ctx, `SELECT coming_soon, title FROM modules WHERE id=$1`, placeholder).Scan(&comingSoon, &title)
	_ = st.DB.QueryRow(ctx, `SELECT count(*) FROM lessons WHERE module_id=$1`, placeholder).Scan(&lessons)
	_ = st.DB.QueryRow(ctx, `SELECT count(*) FROM challenges WHERE module_id=$1`, placeholder).Scan(&challenges)
	if comingSoon || lessons != 1 || challenges != 1 || title != "Placeholder" {
		t.Errorf("placeholder: coming_soon=%v lessons=%d challenges=%d title=%q", comingSoon, lessons, challenges, title)
	}
	_ = st.DB.QueryRow(ctx, `SELECT coming_soon FROM modules WHERE id=$1`, edited).Scan(&comingSoon)
	_ = st.DB.QueryRow(ctx, `SELECT count(*) FROM lessons WHERE module_id=$1`, edited).Scan(&lessons)
	if !comingSoon || lessons != 1 {
		t.Errorf("a module with admin content must not change: coming_soon=%v lessons=%d", comingSoon, lessons)
	}
	var missing int
	_ = st.DB.QueryRow(ctx, `SELECT count(*) FROM modules WHERE id='zz-upgrade-missing'`).Scan(&missing)
	if missing != 0 {
		t.Error("a module missing from the database (deleted by an admin) must not be recreated")
	}
	if again, err := st.SeedNewModules(ctx, seed); err != nil || len(again) != 0 {
		t.Errorf("second run must be a no-op, filled %v err %v", again, err)
	}
	// The real seed has nothing to add to a database seeded by this release.
	if got, err := st.SeedNewModules(ctx, full); err != nil || len(got) != 0 {
		t.Errorf("real seed filled %v err %v", got, err)
	}
}
