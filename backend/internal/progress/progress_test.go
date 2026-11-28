package progress

import "testing"

func mods() []ModuleInput {
	return []ModuleInput{
		{ID: "m0", Title: "Module 0", Lessons: []string{"l1", "l2"}, Challenges: []string{"c1"}},
		{ID: "m1", Title: "Module 1", Lessons: []string{"l3"}, Challenges: []string{"c2"}},
		{ID: "m9", Title: "Module 9", ComingSoon: true},
		{ID: "m2", Title: "Module 2", Lessons: []string{"l4"}},
	}
}

func facts() Facts {
	return Facts{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
}

func TestFreshLearner(t *testing.T) {
	s := Compute(mods(), facts())
	if s[0].State != Available || s[0].Lessons[0].State != Available || s[0].Lessons[1].State != Locked || s[0].Challenges[0].State != Locked {
		t.Fatalf("%+v", s[0])
	}
	if s[1].State != Locked || s[1].Lessons[0].State != Locked {
		t.Fatalf("%+v", s[1])
	}
	if s[1].UnlockHint != "Complete Module 0 first (2 lessons and 1 challenge left)." {
		t.Fatalf("hint %q", s[1].UnlockHint)
	}
	if s[2].State != ComingSoon {
		t.Fatal("coming soon")
	}
	if k, id, _ := Next(s); k != "lesson" || id != "l1" {
		t.Fatal(k, id)
	}
}

func TestLessonsUnlockSequentially(t *testing.T) {
	f := facts()
	f.LessonsCompleted["l1"] = true
	s := Compute(mods(), f)
	if s[0].Lessons[1].State != Available || s[0].State != InProgress || s[0].Challenges[0].State != Locked {
		t.Fatalf("%+v", s[0])
	}
	f.LessonsCompleted["l2"] = true
	s = Compute(mods(), f)
	if s[0].Challenges[0].State != Available {
		t.Fatalf("challenge should unlock after lessons: %+v", s[0])
	}
}

func TestFailedChallengeDoesNotUnlockNextModule(t *testing.T) {
	f := facts()
	f.LessonsCompleted["l1"], f.LessonsCompleted["l2"] = true, true
	f.ChallengesAttempted["c1"] = true // attempted but not passed
	s := Compute(mods(), f)
	if s[0].Challenges[0].State != InProgress || s[1].State != Locked {
		t.Fatalf("%+v / %+v", s[0], s[1])
	}
	f.ChallengesPassed["c1"] = true
	s = Compute(mods(), f)
	if s[0].State != Completed || s[1].State != Available {
		t.Fatalf("%+v / %+v", s[0], s[1])
	}
}

func TestComingSoonDoesNotBlock(t *testing.T) {
	f := facts()
	for _, id := range []string{"l1", "l2", "l3"} {
		f.LessonsCompleted[id] = true
	}
	f.ChallengesPassed["c1"], f.ChallengesPassed["c2"] = true, true
	s := Compute(mods(), f)
	if s[3].State != Available {
		t.Fatalf("module after coming-soon should unlock: %+v", s[3])
	}
	if st, m := ItemAccess(s, "l4"); st != Available || m.ID != "m2" {
		t.Fatal(st)
	}
}

func TestCompletedContentStaysOpenWhenEarlierContentAdded(t *testing.T) {
	// An admin adds a new lesson to module 0 after a learner finished module 1.
	m := mods()
	m[0].Lessons = append(m[0].Lessons, "l-new")
	f := facts()
	for _, id := range []string{"l1", "l2", "l3"} {
		f.LessonsCompleted[id] = true
	}
	f.ChallengesPassed["c1"], f.ChallengesPassed["c2"] = true, true
	s := Compute(m, f)
	if s[0].Lessons[2].State != Available {
		t.Fatal("new lesson should be available")
	}
	if s[1].State != Completed || s[1].Lessons[0].State != Completed {
		t.Fatalf("finished module must stay reviewable: %+v", s[1])
	}
}
