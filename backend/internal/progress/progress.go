// Package progress computes roadmap state and unlock rules. It is pure (no
// database access) so the rules are easy to test.
//
// Rules:
//   - The first module with content is available.
//   - A module unlocks when the previous module with content is complete.
//   - Inside an unlocked module, lesson N unlocks when lesson N-1 is complete.
//   - A module's challenges unlock when all its lessons are complete.
//   - A module is complete when all lessons are complete and all challenges passed.
//   - "Coming soon" modules (no published content) never block progression.
//   - Completed content always stays open for review.
package progress

import "fmt"

const (
	Locked     = "locked"
	Available  = "available"
	InProgress = "in_progress"
	Completed  = "completed"
	ComingSoon = "coming_soon"
)

type ModuleInput struct {
	ID         string
	Title      string
	Position   int
	ComingSoon bool
	Lessons    []string
	Challenges []string
}

type Facts struct {
	LessonsCompleted    map[string]bool
	LessonsStarted      map[string]bool
	ChallengesPassed    map[string]bool
	ChallengesAttempted map[string]bool
}

type ItemState struct {
	ID    string `json:"id"`
	State string `json:"state"`
}

type ModuleState struct {
	ID              string      `json:"id"`
	State           string      `json:"state"`
	LessonsDone     int         `json:"lessons_done"`
	LessonsTotal    int         `json:"lessons_total"`
	ChallengesDone  int         `json:"challenges_done"`
	ChallengesTotal int         `json:"challenges_total"`
	Lessons         []ItemState `json:"lessons"`
	Challenges      []ItemState `json:"challenges"`
	// UnlockHint explains exactly what is needed to open a locked module or
	// its challenges.
	UnlockHint string `json:"unlock_hint,omitempty"`
}

func (m ModuleInput) hasContent() bool {
	return !m.ComingSoon && len(m.Lessons)+len(m.Challenges) > 0
}

// Compute returns one ModuleState per input module, in order.
func Compute(mods []ModuleInput, f Facts) []ModuleState {
	out := make([]ModuleState, 0, len(mods))
	prevComplete := true
	prevTitle := ""
	prevRemaining := ""
	for _, m := range mods {
		ms := ModuleState{ID: m.ID, LessonsTotal: len(m.Lessons), ChallengesTotal: len(m.Challenges),
			Lessons: []ItemState{}, Challenges: []ItemState{}}
		if !m.hasContent() {
			ms.State = ComingSoon
			for _, id := range m.Lessons {
				ms.Lessons = append(ms.Lessons, ItemState{id, Locked})
			}
			for _, id := range m.Challenges {
				ms.Challenges = append(ms.Challenges, ItemState{id, Locked})
			}
			out = append(out, ms)
			continue
		}
		unlocked := prevComplete
		started := false
		prevLessonDone := true
		for _, id := range m.Lessons {
			st := Locked
			switch {
			case f.LessonsCompleted[id]:
				st = Completed
				ms.LessonsDone++
				started = true
			case unlocked && prevLessonDone:
				st = Available
				if f.LessonsStarted[id] {
					st = InProgress
					started = true
				}
			}
			prevLessonDone = f.LessonsCompleted[id]
			ms.Lessons = append(ms.Lessons, ItemState{id, st})
		}
		allLessons := ms.LessonsDone == ms.LessonsTotal
		for _, id := range m.Challenges {
			st := Locked
			switch {
			case f.ChallengesPassed[id]:
				st = Completed
				ms.ChallengesDone++
				started = true
			case unlocked && allLessons:
				st = Available
				if f.ChallengesAttempted[id] {
					st = InProgress
					started = true
				}
			}
			ms.Challenges = append(ms.Challenges, ItemState{id, st})
		}
		complete := allLessons && ms.ChallengesDone == ms.ChallengesTotal
		switch {
		case complete && (unlocked || ms.LessonsDone+ms.ChallengesDone > 0):
			ms.State = Completed
		case !unlocked:
			ms.State = Locked
			ms.UnlockHint = fmt.Sprintf("Complete %s first (%s).", prevTitle, prevRemaining)
		case started:
			ms.State = InProgress
		default:
			ms.State = Available
		}
		if unlocked && !allLessons && ms.ChallengesTotal > 0 {
			ms.UnlockHint = fmt.Sprintf("Finish all %d lessons in this module to unlock its challenges.", ms.LessonsTotal)
		}
		prevComplete = complete && unlocked
		prevTitle = m.Title
		prevRemaining = remaining(ms)
		out = append(out, ms)
	}
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func remaining(ms ModuleState) string {
	l := ms.LessonsTotal - ms.LessonsDone
	c := ms.ChallengesTotal - ms.ChallengesDone
	switch {
	case l > 0 && c > 0:
		return plural(l, "lesson") + " and " + plural(c, "challenge") + " left"
	case l > 0:
		return plural(l, "lesson") + " left"
	case c > 0:
		return plural(c, "challenge") + " left"
	}
	return "nothing left"
}

// ItemAccess finds the state of a lesson or challenge across modules.
func ItemAccess(states []ModuleState, id string) (state string, module *ModuleState) {
	for i := range states {
		for _, l := range states[i].Lessons {
			if l.ID == id {
				return l.State, &states[i]
			}
		}
		for _, c := range states[i].Challenges {
			if c.ID == id {
				return c.State, &states[i]
			}
		}
	}
	return "", nil
}

// Next returns the first lesson or challenge that is available or in
// progress — the "continue learning" target. kind is "lesson" or "challenge".
func Next(states []ModuleState) (kind, id, moduleID string) {
	for _, m := range states {
		for _, l := range m.Lessons {
			if l.State == Available || l.State == InProgress {
				return "lesson", l.ID, m.ID
			}
		}
		for _, c := range m.Challenges {
			if c.State == Available || c.State == InProgress {
				return "challenge", c.ID, m.ID
			}
		}
	}
	return "", "", ""
}
