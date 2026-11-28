package api

// Integration test of the core learner journey against a real PostgreSQL.
// Run with:
//   KUBELAB_TEST_DATABASE_URL=postgres://kubelab:kubelab-dev-password@localhost:5433/kubelab?sslmode=disable go test ./internal/api/
// Skipped when the variable is unset.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"kubelab/internal/challenge"
	"kubelab/internal/content"
	"kubelab/internal/platform"
	"kubelab/internal/store"
	"kubelab/migrations"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, http: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body any) (int, map[string]any) {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else if method != "GET" {
		rd = bytes.NewReader([]byte("{}"))
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	if method != "GET" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (c *client) ok(method, path string, body any) map[string]any {
	c.t.Helper()
	st, out := c.do(method, path, body)
	if st >= 300 {
		c.t.Fatalf("%s %s: %d %v", method, path, st, out)
	}
	return out
}

func get[T any](m map[string]any, keys ...string) T {
	var cur any = m
	for _, k := range keys {
		cur = cur.(map[string]any)[k]
	}
	return cur.(T)
}

func setup(t *testing.T) (*httptest.Server, *store.Store) {
	url := os.Getenv("KUBELAB_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("KUBELAB_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := platform.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := platform.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	st := store.New(pool)
	seed, err := content.LoadSeed()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SeedIfEmpty(ctx, seed); err != nil {
		t.Fatal(err)
	}
	cfg := platform.Config{SessionTTL: time.Hour, LabTTL: time.Hour}
	srv := httptest.NewServer(New(cfg, st).Handler())
	t.Cleanup(srv.Close)
	return srv, st
}

func answersFor(qs []challenge.Question) map[string]challenge.Answer {
	out := map[string]challenge.Answer{}
	for _, q := range qs {
		switch q.Kind {
		case "single", "multi":
			out[q.ID] = challenge.Answer{Selected: q.Answer}
		case "order":
			o := []string{}
			for _, i := range q.Answer {
				o = append(o, q.Options[i])
			}
			out[q.ID] = challenge.Answer{Order: o}
		case "match":
			out[q.ID] = challenge.Answer{Matches: q.Matches}
		}
	}
	return out
}

// Commands that complete the required exercises of lessons on the way to
// the first Pod challenge.
var journeyExercises = map[string][]string{
	"creating-pods": {"kubectl run hello --image=httpd --port=80", "kubectl get pods", "APPLY:pod.yaml"},
	"pod-errors":    {"kubectl run typo --image=ngnix", "kubectl delete pod typo", "kubectl run fixed --image=nginx", "kubectl get pods"},
}

const journeyPod = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: cache\n  labels:\n    tier: backend\nspec:\n  containers:\n    - name: redis\n      image: redis\n"

func TestLearnerJourney(t *testing.T) {
	srv, st := setup(t)
	tree, err := st.LoadTree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	lessonByID := map[string]store.Lesson{}
	for _, l := range tree.Lessons {
		lessonByID[l.ID] = l
	}
	chByID := map[string]store.Challenge{}
	for _, c := range tree.Challenges {
		chByID[c.ID] = c
	}

	u := newClient(t, srv.URL)
	email := fmt.Sprintf("learner-%d@example.com", time.Now().UnixNano())

	// Not signed in → 401.
	if st, _ := u.do("GET", "/api/v1/me/roadmap", nil); st != 401 {
		t.Fatalf("want 401, got %d", st)
	}
	// CSRF guard: non-JSON POST is rejected.
	req, _ := http.NewRequest("POST", srv.URL+"/api/v1/auth/login", bytes.NewReader([]byte("email=x")))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 415 {
		t.Fatalf("form POST should be rejected, got %d", res.StatusCode)
	}

	// 1. Register.
	u.ok("POST", "/api/v1/auth/register", map[string]any{"email": email, "password": "correct horse", "display_name": "Ada"})
	if st, _ := u.do("POST", "/api/v1/auth/register", map[string]any{"email": email, "password": "correct horse", "display_name": "Ada"}); st != 409 {
		t.Fatalf("duplicate email should conflict, got %d", st)
	}

	// 2. Roadmap: first module available, Pods module locked.
	rm := u.ok("GET", "/api/v1/me/roadmap", nil)
	mods := get[[]any](rm, "modules")
	if s := mods[0].(map[string]any)["state"]; s != "available" {
		t.Fatalf("module 0 state %v", s)
	}
	if s := mods[2].(map[string]any)["state"]; s != "locked" {
		t.Fatalf("module 2 state %v", s)
	}
	if st, body := u.do("GET", "/api/v1/challenges/create-web-pod", nil); st != 403 || get[string](body, "error", "code") != "locked" {
		t.Fatalf("locked challenge: %d %v", st, body)
	}
	// Learners can't reach admin routes.
	if st, _ := u.do("GET", "/api/v1/admin/content", nil); st != 403 {
		t.Fatalf("admin route should be forbidden, got %d", st)
	}

	// 3. Work through the course in order until the Pod challenge.
	for i := 0; i < 40; i++ {
		next := get[map[string]any](u.ok("GET", "/api/v1/me/roadmap", nil), "next")
		kind, id := next["kind"].(string), next["id"].(string)
		if id == "create-web-pod" {
			break
		}
		if kind == "lesson" {
			l := lessonByID[id]
			u.ok("GET", "/api/v1/lessons/"+id, nil)
			if st, _ := u.do("POST", "/api/v1/lessons/"+id+"/complete", nil); len(l.Body.RequiredExercises())+len(l.Body.KnowledgeCheck) > 0 && st != 409 {
				t.Fatalf("lesson %s completed without doing the work (status %d)", id, st)
			}
			if l.Body.HasLab() {
				lab := get[map[string]any](u.ok("POST", "/api/v1/labs", map[string]any{"context": "lesson:" + id}), "lab")
				for _, cmd := range journeyExercises[id] {
					if cmd == "APPLY:pod.yaml" {
						u.ok("POST", "/api/v1/labs/"+lab["id"].(string)+"/apply", map[string]any{"filename": "pod.yaml", "content": journeyPod})
						u.ok("POST", "/api/v1/labs/"+lab["id"].(string)+"/commands", map[string]any{"command": "kubectl get pods"})
						continue
					}
					u.ok("POST", "/api/v1/labs/"+lab["id"].(string)+"/commands", map[string]any{"command": cmd})
				}
			}
			if len(l.Body.KnowledgeCheck) > 0 {
				res := u.ok("POST", "/api/v1/lessons/"+id+"/check", map[string]any{"answers": answersFor(l.Body.KnowledgeCheck)})
				if res["passed"] != true {
					t.Fatalf("knowledge check %s: %v", id, res)
				}
			}
			u.ok("POST", "/api/v1/lessons/"+id+"/complete", nil)
		} else {
			c := chByID[id]
			u.ok("POST", "/api/v1/challenges/"+id+"/start", nil)
			res := u.ok("POST", "/api/v1/challenges/"+id+"/submit", map[string]any{"answers": answersFor(c.Def.Questions)})
			if get[bool](res, "attempt", "passed") != true {
				t.Fatalf("quiz %s did not pass: %v", id, res)
			}
		}
	}

	// 4. The Pod challenge: start a lab, submit too early, then do it.
	start := u.ok("POST", "/api/v1/challenges/create-web-pod/start", nil)
	labID := get[string](start, "lab", "id")
	fail := u.ok("POST", "/api/v1/challenges/create-web-pod/submit", nil)
	if get[bool](fail, "attempt", "passed") {
		t.Fatal("empty lab must not pass")
	}
	if len(get[[]any](fail, "unlocked_modules")) != 0 {
		t.Fatal("failed attempt must not unlock anything")
	}
	hint := u.ok("POST", "/api/v1/challenges/create-web-pod/hint", nil)
	if len(get[[]any](hint, "hints")) != 1 {
		t.Fatalf("hint: %v", hint)
	}
	// Shell commands never reach the host.
	res := u.ok("POST", "/api/v1/labs/"+labID+"/commands", map[string]any{"command": "rm -rf /"})
	if get[bool](res, "result", "error") != true {
		t.Fatal("rm must be refused")
	}
	u.ok("POST", "/api/v1/labs/"+labID+"/commands", map[string]any{"command": "kubectl run web --image=nginx --port=80"})
	pass := u.ok("POST", "/api/v1/challenges/create-web-pod/submit", nil)
	if !get[bool](pass, "attempt", "passed") {
		t.Fatalf("should pass: %v", pass["attempt"])
	}
	if score := get[float64](pass, "attempt", "score"); score >= 100 || score < 70 {
		t.Fatalf("score should include the hint and retry penalties, got %v", score)
	}
	if get[string](pass, "solution_notes") == "" {
		t.Fatal("solution notes unlock after passing")
	}

	// 5. Another learner cannot touch this lab.
	other := newClient(t, srv.URL)
	other.ok("POST", "/api/v1/auth/register", map[string]any{"email": "other-" + email, "password": "correct horse", "display_name": "Eve"})
	if st, _ := other.do("POST", "/api/v1/labs/"+labID+"/commands", map[string]any{"command": "kubectl delete pod web"}); st != 404 {
		t.Fatalf("other user's lab access should be 404, got %d", st)
	}

	// 6. Log out, log back in: progress persisted and the next item is unlocked.
	u.ok("POST", "/api/v1/auth/logout", nil)
	if st, _ := u.do("GET", "/api/v1/me", nil); st != 401 {
		t.Fatal("logout should end the session")
	}
	u.ok("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": "correct horse"})
	prog := u.ok("GET", "/api/v1/me/progress", nil)
	if get[float64](prog, "challenges_passed") < 3 {
		t.Fatalf("progress not persisted: %v", prog)
	}
	if n := get[string](prog, "next", "id"); n != "fix-and-label" {
		t.Fatalf("next item should be fix-and-label, got %s", n)
	}
	lab := u.ok("POST", "/api/v1/labs", map[string]any{"context": "challenge:create-web-pod"})
	if get[string](lab, "lab", "id") != labID {
		t.Fatal("lab should resume after re-login")
	}
}

func TestAdminPublishFlow(t *testing.T) {
	srv, st := setup(t)
	ctx := context.Background()
	email := fmt.Sprintf("admin-%d@example.com", time.Now().UnixNano())
	a := newClient(t, srv.URL)
	a.ok("POST", "/api/v1/auth/register", map[string]any{"email": email, "password": "correct horse", "display_name": "Admin"})
	if _, err := st.DB.Exec(ctx, `UPDATE users SET role='admin' WHERE email=$1`, email); err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprintf("draft-%d", time.Now().UnixNano())
	// Invalid content is rejected with a useful message.
	if code, body := a.do("POST", "/api/v1/admin/lessons", map[string]any{"id": id, "module_id": "m2-pods", "title": "Draft",
		"body": map[string]any{"summary": "s", "objectives": []string{"o"}, "sections": []any{map[string]any{"type": "diagram", "diagram_type": "mermaid", "content": "flowchart TD\nA-->B\nclick A href \"javascript:alert(1)\""}}}}); code != 422 {
		t.Fatalf("unsafe diagram accepted: %d %v", code, body)
	}
	a.ok("POST", "/api/v1/admin/lessons", map[string]any{"id": id, "module_id": "m2-pods", "title": "Draft",
		"body": map[string]any{"summary": "s", "objectives": []string{"o"}, "sections": []any{map[string]any{"type": "markdown", "content": "Hello"}}}})
	learner := newClient(t, srv.URL)
	learner.ok("POST", "/api/v1/auth/register", map[string]any{"email": "l-" + email, "password": "correct horse", "display_name": "L"})
	if code, _ := learner.do("GET", "/api/v1/lessons/"+id, nil); code != 404 {
		t.Fatalf("unpublished lesson visible to learners: %d", code)
	}
	a.ok("POST", "/api/v1/admin/content/lesson/"+id+"/publish", map[string]any{"published": true})
	if code, _ := learner.do("GET", "/api/v1/lessons/"+id, nil); code != 403 {
		t.Fatalf("published lesson in a locked module should be 403, got %d", code)
	}
	ev := a.ok("GET", "/api/v1/admin/audit", nil)
	if len(get[[]any](ev, "events")) == 0 {
		t.Fatal("admin changes should be audited")
	}
	a.ok("DELETE", "/api/v1/admin/content/lesson/"+id, nil)
}
