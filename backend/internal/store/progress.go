package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"kubelab/internal/challenge"
)

type LessonProgress struct {
	LessonID       string     `json:"lesson_id"`
	StartedAt      time.Time  `json:"started_at"`
	LastActivityAt time.Time  `json:"last_activity_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	TimeSpentSec   int        `json:"time_spent_sec"`
	ExercisesDone  []string   `json:"exercises_done"`
	CheckPassed    bool       `json:"check_passed"`
}

func (s *Store) LessonProgressAll(ctx context.Context, userID string) (map[string]LessonProgress, error) {
	rows, err := s.DB.Query(ctx, `SELECT lesson_id, started_at, last_activity_at, completed_at, time_spent_sec, exercises_done, check_passed
		FROM user_lesson_progress WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (LessonProgress, error) {
		var p LessonProgress
		err := r.Scan(&p.LessonID, &p.StartedAt, &p.LastActivityAt, &p.CompletedAt, &p.TimeSpentSec, &p.ExercisesDone, &p.CheckPassed)
		if p.ExercisesDone == nil {
			p.ExercisesDone = []string{}
		}
		return p, err
	})
	if err != nil {
		return nil, err
	}
	out := map[string]LessonProgress{}
	for _, p := range list {
		out[p.LessonID] = p
	}
	return out, nil
}

// TouchLesson records that a learner opened (or is still reading) a lesson.
// addSeconds is capped by the caller.
func (s *Store) TouchLesson(ctx context.Context, userID, lessonID string, addSeconds int) (LessonProgress, error) {
	var p LessonProgress
	err := s.DB.QueryRow(ctx, `INSERT INTO user_lesson_progress (user_id, lesson_id, time_spent_sec) VALUES ($1,$2,$3)
		ON CONFLICT (user_id, lesson_id) DO UPDATE SET last_activity_at=now(),
			time_spent_sec = user_lesson_progress.time_spent_sec + EXCLUDED.time_spent_sec
		RETURNING lesson_id, started_at, last_activity_at, completed_at, time_spent_sec, exercises_done, check_passed`,
		userID, lessonID, addSeconds).Scan(&p.LessonID, &p.StartedAt, &p.LastActivityAt, &p.CompletedAt, &p.TimeSpentSec, &p.ExercisesDone, &p.CheckPassed)
	return p, err
}

// AddExercisesDone merges newly completed exercise IDs (never removes any:
// once a learner has done an exercise it stays done even if they later
// delete the resources).
func (s *Store) AddExercisesDone(ctx context.Context, userID, lessonID string, ids []string) ([]string, error) {
	b, _ := json.Marshal(ids)
	var out []string
	err := s.DB.QueryRow(ctx, `INSERT INTO user_lesson_progress (user_id, lesson_id, exercises_done) VALUES ($1,$2,$3)
		ON CONFLICT (user_id, lesson_id) DO UPDATE SET last_activity_at=now(),
			exercises_done = (SELECT COALESCE(jsonb_agg(DISTINCT e), '[]'::jsonb) FROM jsonb_array_elements_text(user_lesson_progress.exercises_done || EXCLUDED.exercises_done) e)
		RETURNING exercises_done`, userID, lessonID, b).Scan(&out)
	return out, err
}

func (s *Store) SetCheckPassed(ctx context.Context, userID, lessonID string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO user_lesson_progress (user_id, lesson_id, check_passed) VALUES ($1,$2,true)
		ON CONFLICT (user_id, lesson_id) DO UPDATE SET check_passed=true, last_activity_at=now()`, userID, lessonID)
	return err
}

func (s *Store) CompleteLesson(ctx context.Context, userID, lessonID string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO user_lesson_progress (user_id, lesson_id, completed_at) VALUES ($1,$2,now())
		ON CONFLICT (user_id, lesson_id) DO UPDATE SET completed_at=COALESCE(user_lesson_progress.completed_at, now()), last_activity_at=now()`,
		userID, lessonID)
	return err
}

// ---- challenges -------------------------------------------------------------------

type ChallengeSummary struct {
	Attempts  int  `json:"attempts"`
	Passed    bool `json:"passed"`
	BestScore int  `json:"best_score"`
}

func (s *Store) ChallengeSummaries(ctx context.Context, userID string) (map[string]ChallengeSummary, error) {
	rows, err := s.DB.Query(ctx, `SELECT challenge_id, count(*), bool_or(passed), max(score) FROM challenge_attempts WHERE user_id=$1 GROUP BY challenge_id`, userID)
	if err != nil {
		return nil, err
	}
	out := map[string]ChallengeSummary{}
	for rows.Next() {
		var id string
		var cs ChallengeSummary
		if err := rows.Scan(&id, &cs.Attempts, &cs.Passed, &cs.BestScore); err != nil {
			return nil, err
		}
		out[id] = cs
	}
	return out, rows.Err()
}

// StartedChallenges returns challenges the learner opened (hint row exists).
func (s *Store) StartedChallenges(ctx context.Context, userID string) (map[string]bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT challenge_id FROM challenge_hint_usage WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	out := map[string]bool{}
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}

func (s *Store) StartChallenge(ctx context.Context, userID, challengeID string) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO challenge_hint_usage (user_id, challenge_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, userID, challengeID)
	return err
}

func (s *Store) HintsRevealed(ctx context.Context, userID, challengeID string) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT hints_revealed FROM challenge_hint_usage WHERE user_id=$1 AND challenge_id=$2`, userID, challengeID).Scan(&n)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return n, err
}

// RevealHint increments the revealed count up to max and returns the new count.
func (s *Store) RevealHint(ctx context.Context, userID, challengeID string, max int) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `INSERT INTO challenge_hint_usage (user_id, challenge_id, hints_revealed) VALUES ($1,$2, LEAST(1,$3::int))
		ON CONFLICT (user_id, challenge_id) DO UPDATE SET hints_revealed = LEAST(challenge_hint_usage.hints_revealed + 1, $3::int)
		RETURNING hints_revealed`, userID, challengeID, max).Scan(&n)
	return n, err
}

type Attempt struct {
	ID            int64                   `json:"id"`
	ChallengeID   string                  `json:"challenge_id"`
	Score         int                     `json:"score"`
	Passed        bool                    `json:"passed"`
	HintsUsed     int                     `json:"hints_used"`
	CommandsCount int                     `json:"commands_count"`
	Breakdown     challenge.Score         `json:"breakdown"`
	Results       []challenge.CheckResult `json:"results"`
	CreatedAt     time.Time               `json:"created_at"`
}

func (s *Store) InsertAttempt(ctx context.Context, userID string, a *Attempt) error {
	bd, _ := json.Marshal(a.Breakdown)
	rs, _ := json.Marshal(a.Results)
	return s.DB.QueryRow(ctx, `INSERT INTO challenge_attempts (user_id, challenge_id, score, passed, hints_used, commands_count, breakdown, results)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at`,
		userID, a.ChallengeID, a.Score, a.Passed, a.HintsUsed, a.CommandsCount, bd, rs).Scan(&a.ID, &a.CreatedAt)
}

// Attempts lists a user's attempts, newest first; challengeID may be empty.
func (s *Store) Attempts(ctx context.Context, userID, challengeID string, limit int) ([]Attempt, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, challenge_id, score, passed, hints_used, commands_count, breakdown, results, created_at
		FROM challenge_attempts WHERE user_id=$1 AND ($2 = '' OR challenge_id=$2) ORDER BY id DESC LIMIT $3`, userID, challengeID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Attempt, error) {
		var a Attempt
		err := r.Scan(&a.ID, &a.ChallengeID, &a.Score, &a.Passed, &a.HintsUsed, &a.CommandsCount, &a.Breakdown, &a.Results, &a.CreatedAt)
		return a, err
	})
}

func (s *Store) CountAttempts(ctx context.Context, userID, challengeID string) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM challenge_attempts WHERE user_id=$1 AND challenge_id=$2`, userID, challengeID).Scan(&n)
	return n, err
}

// ---- analytics -----------------------------------------------------------------------

type ChallengeStat struct {
	ChallengeID string  `json:"challenge_id"`
	Learners    int     `json:"learners"`
	Attempts    int     `json:"attempts"`
	Passed      int     `json:"passed_learners"`
	PassRate    float64 `json:"pass_rate"`
	AvgScore    float64 `json:"avg_best_score"`
	AvgHints    float64 `json:"avg_hints"`
	AvgAttempts float64 `json:"avg_attempts_to_pass"`
}

type LessonStat struct {
	LessonID   string  `json:"lesson_id"`
	Started    int     `json:"started"`
	Completed  int     `json:"completed"`
	AvgMinutes float64 `json:"avg_minutes"`
}

type Analytics struct {
	Learners       int             `json:"learners"`
	ActiveLearners int             `json:"active_learners_7d"`
	Challenges     []ChallengeStat `json:"challenges"`
	Lessons        []LessonStat    `json:"lessons"`
}

func (s *Store) Analytics(ctx context.Context) (*Analytics, error) {
	a := &Analytics{Challenges: []ChallengeStat{}, Lessons: []LessonStat{}}
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users WHERE role='learner'`).Scan(&a.Learners); err != nil {
		return nil, err
	}
	if err := s.DB.QueryRow(ctx, `SELECT count(DISTINCT user_id) FROM user_lesson_progress WHERE last_activity_at > now() - interval '7 days'`).Scan(&a.ActiveLearners); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `
		WITH per_user AS (
			SELECT challenge_id, user_id, count(*) AS attempts, bool_or(passed) AS passed, max(score) AS best,
			       max(hints_used) AS hints,
			       min(CASE WHEN passed THEN rn END) AS attempts_to_pass
			FROM (SELECT *, row_number() OVER (PARTITION BY user_id, challenge_id ORDER BY id) AS rn FROM challenge_attempts) x
			GROUP BY challenge_id, user_id)
		SELECT challenge_id, count(*), sum(attempts), count(*) FILTER (WHERE passed),
		       avg(best), avg(hints), COALESCE(avg(attempts_to_pass), 0)
		FROM per_user GROUP BY challenge_id ORDER BY challenge_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var c ChallengeStat
		if err := rows.Scan(&c.ChallengeID, &c.Learners, &c.Attempts, &c.Passed, &c.AvgScore, &c.AvgHints, &c.AvgAttempts); err != nil {
			return nil, err
		}
		if c.Learners > 0 {
			c.PassRate = float64(c.Passed) / float64(c.Learners)
		}
		a.Challenges = append(a.Challenges, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.DB.Query(ctx, `SELECT lesson_id, count(*), count(completed_at), COALESCE(avg(time_spent_sec)/60.0, 0)
		FROM user_lesson_progress GROUP BY lesson_id ORDER BY lesson_id`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var l LessonStat
		if err := rows.Scan(&l.LessonID, &l.Started, &l.Completed, &l.AvgMinutes); err != nil {
			return nil, err
		}
		a.Lessons = append(a.Lessons, l)
	}
	return a, rows.Err()
}
