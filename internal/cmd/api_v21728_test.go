package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/SeventhingsCompany/customer-api-cli/internal/exitcode"
)

// recAPI records every request and answers from a route table keyed by
// "METHOD path".
type recAPI struct {
	mu     sync.Mutex
	reqs   []string // "METHOD path?query"
	bodies []string
	routes map[string]func(w http.ResponseWriter, r *http.Request)
	srv    *httptest.Server
}

func newRecAPI(t *testing.T, routes map[string]func(w http.ResponseWriter, r *http.Request)) *recAPI {
	a := &recAPI{routes: routes}
	a.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/customer-api/v1/")
		b, _ := io.ReadAll(r.Body)
		a.mu.Lock()
		a.reqs = append(a.reqs, r.Method+" "+path+"?"+r.URL.RawQuery)
		a.bodies = append(a.bodies, string(b))
		a.mu.Unlock()
		if h, ok := a.routes[r.Method+" "+path]; ok {
			h(w, r)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(a.srv.Close)
	return a
}

func (a *recAPI) env(t *testing.T) map[string]string {
	return map[string]string{
		"SEVENTHINGS_CONFIG_DIR":       t.TempDir(),
		"SEVENTHINGS_CREDENTIAL_STORE": "file",
		"SEVENTHINGS_BASE_URL":         a.srv.URL,
		"SEVENTHINGS_TOKEN":            "test-token",
		"SEVENTHINGS_RATE_LIMIT":       "0",
	}
}

// last returns the most recent request and its body.
func (a *recAPI) last() (req, body string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.reqs) == 0 {
		return "", ""
	}
	return a.reqs[len(a.reqs)-1], a.bodies[len(a.bodies)-1]
}

func jsonReply(v any) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(v) }
}

func noContent(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }

func needQuery(t *testing.T, req string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(req, p) {
			t.Errorf("request %q lacks %q", req, p)
		}
	}
}

func TestCategoriesList(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET categories": jsonReply(map[string]any{"items": []map[string]any{{"uuid": "c1", "id": 1, "name": "IT", "position": 1}}, "page": 1, "per_page": 50, "total": 1}),
	})
	r := run(t, api.env(t), "", "categories", "list", "--page", "2", "--per-page", "5")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	if items := r.json(t).([]any); len(items) != 1 || items[0].(map[string]any)["name"] != "IT" {
		t.Fatalf("output: %s", r.out)
	}
	req, _ := api.last()
	needQuery(t, req, "page=2", "per_page=5")
}

func TestCategoriesListAllPages(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET categories": func(w http.ResponseWriter, r *http.Request) {
			page := r.URL.Query().Get("page")
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"uuid": "c" + page, "name": "n" + page}}, "total": 3})
		},
	})
	r := run(t, api.env(t), "", "categories", "list", "--all", "--per-page", "1")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	if lines := strings.Split(strings.TrimSpace(r.out), "\n"); len(lines) != 3 {
		t.Fatalf("want 3 NDJSON lines:\n%s", r.out)
	}
}

func TestObjectComments(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET object/o1/comments": jsonReply(map[string]any{"items": []map[string]any{{"uuid": "k1", "text": "hi"}}, "total": 1}),
		"POST object/o1/comments": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location-UUID", "k2")
			w.WriteHeader(http.StatusCreated)
		},
		"DELETE object/o1/comments/k1":            noContent,
		"PUT object/o1/comments/k1/resolution":    noContent,
		"DELETE object/o1/comments/k1/resolution": noContent,
	})
	env := api.env(t)

	r := run(t, env, "", "objects", "comments", "list", "o1")
	if r.code != 0 || r.json(t).([]any)[0].(map[string]any)["text"] != "hi" {
		t.Fatalf("list: exit %d %s %s", r.code, r.out, r.err)
	}

	r = run(t, env, "", "objects", "comments", "create", "o1", "--text", "Repair done")
	if r.code != 0 || r.json(t).(map[string]any)["uuid"] != "k2" {
		t.Fatalf("create: exit %d %s %s", r.code, r.out, r.err)
	}
	if _, body := api.last(); body != `{"text":"Repair done"}` {
		t.Errorf("create body %s", body)
	}

	if r = run(t, env, "", "objects", "comments", "create", "o1"); r.code != exitcode.Usage {
		t.Errorf("create without text: exit %d", r.code)
	}

	// Delete is destructive.
	if r = run(t, env, "", "objects", "comments", "delete", "o1", "k1"); r.code != exitcode.Usage {
		t.Errorf("delete without --yes: exit %d", r.code)
	}
	for _, tc := range []struct {
		args []string
		want string
		key  string
	}{
		{[]string{"delete", "o1", "k1", "--yes"}, "DELETE object/o1/comments/k1?", "deleted"},
		{[]string{"resolve", "o1", "k1"}, "PUT object/o1/comments/k1/resolution?", "resolved"},
		{[]string{"reopen", "o1", "k1"}, "DELETE object/o1/comments/k1/resolution?", "reopened"},
	} {
		r = run(t, env, "", append([]string{"objects", "comments"}, tc.args...)...)
		if r.code != 0 || r.json(t).(map[string]any)[tc.key] != true {
			t.Fatalf("%v: exit %d %s %s", tc.args, r.code, r.out, r.err)
		}
		if req, _ := api.last(); req != tc.want {
			t.Errorf("%v: request %q, want %q", tc.args, req, tc.want)
		}
	}
}

func TestObjectsHistoryUsesPagedEndpoint(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET object/o1/paged-history": jsonReply(map[string]any{"items": []any{}, "page": 1, "per_page": 50, "has_more": true}),
	})
	r := run(t, api.env(t), "", "objects", "history", "o1", "--per-page", "10")
	if r.code != 0 || r.json(t).(map[string]any)["has_more"] != true {
		t.Fatalf("exit %d %s %s", r.code, r.out, r.err)
	}
	req, _ := api.last()
	needQuery(t, req, "per_page=10")
}

func TestTasksListPaged(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET task-management/task-list": jsonReply(map[string]any{"items": []map[string]any{{"uuid": "t1", "tags": []string{"a"}}}, "page": 1, "per_page": 50, "total": 1, "sort": []any{}}),
	})
	r := run(t, api.env(t), "", "tasks", "list", "--status", "open", "--tag", "Summer", "--tag", "x y",
		"--sort", "-deadline", "--filter", "title like fire", "--page", "2", "--assignee", "u1", "--reference-type", "asset")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	if items := r.json(t).([]any); len(items) != 1 {
		t.Fatalf("output: %s", r.out)
	}
	req, _ := api.last()
	// url.Values encodes brackets; compare decoded.
	dec, _ := urlDecode(req)
	needQuery(t, dec, "filter[status][eq]=open", "filter[tags][in][]=Summer", "filter[tags][in][]=x y",
		"filter[title][like][]=fire", "filter[assignees][like][]=u1", "page=2")
	if strings.Contains(dec, "reference_type") {
		t.Errorf("reference_type must not be sent: %s", dec)
	}
	if !strings.Contains(dec, "sort[deadline]=desc") {
		t.Errorf("task sort must be lowercase: %s", dec)
	}
}

func TestTasksListAllPages(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET task-management/task-list": func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Query().Get("page")
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"uuid": "t" + p}}, "total": 2, "sort": []any{}})
		},
	})
	r := run(t, api.env(t), "", "tasks", "list", "--all", "--per-page", "1")
	if lines := strings.Split(strings.TrimSpace(r.out), "\n"); r.code != 0 || len(lines) != 2 {
		t.Fatalf("exit %d:\n%s%s", r.code, r.out, r.err)
	}
}

func TestTaskTagFlags(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"POST task-management/task": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "/customer-api/v1/task-management/task/t9")
			w.WriteHeader(http.StatusCreated)
		},
		"GET task-management/task/t1": jsonReply(map[string]any{"uuid": "t1", "title": "T", "deadline": "2026-12-31", "tags": []string{"keep"},
			"assignees": []any{}, "references": []any{}, "reminders": []any{}}),
		"PUT task-management/task/t1": noContent,
	})
	env := api.env(t)

	r := run(t, env, "", "tasks", "create", "--title", "T", "--deadline", "2026-12-31", "--assignee", "u1", "--object", "o1", "--tag", "a", "--tag", "b")
	if r.code != 0 {
		t.Fatalf("create: exit %d %s", r.code, r.err)
	}
	if _, body := api.last(); !strings.Contains(body, `"tags":["a","b"]`) {
		t.Errorf("create body %s", body)
	}

	// Without tag flags, the update keeps the stored tags.
	r = run(t, env, "", "tasks", "update", "t1", "--title", "T2")
	if r.code != 0 {
		t.Fatalf("update: exit %d %s", r.code, r.err)
	}
	if _, body := api.last(); !strings.Contains(body, `"tags":["keep"]`) {
		t.Errorf("update must keep tags: %s", body)
	}
	r = run(t, env, "", "tasks", "update", "t1", "--tag", "new")
	if _, body := api.last(); r.code != 0 || !strings.Contains(body, `"tags":["new"]`) {
		t.Errorf("replace tags: exit %d body %s", r.code, body)
	}
	r = run(t, env, "", "tasks", "update", "t1", "--clear-tags")
	if _, body := api.last(); r.code != 0 || !strings.Contains(body, `"tags":[]`) {
		t.Errorf("clear tags: exit %d body %s", r.code, body)
	}
	if r = run(t, env, "", "tasks", "update", "t1", "--tag", "x", "--clear-tags"); r.code != exitcode.Usage {
		t.Errorf("conflicting flags: exit %d", r.code)
	}
	if r = run(t, env, "", "tasks", "update", "t1", "--tag", strings.Repeat("x", 65)); r.code != exitcode.Usage {
		t.Errorf("long tag: exit %d", r.code)
	}
}

func rentalRoutes(created func(http.ResponseWriter, *http.Request)) map[string]func(http.ResponseWriter, *http.Request) {
	return map[string]func(http.ResponseWriter, *http.Request){
		"POST rental-management/rental-case": created,
		"GET rental-management/rental-case/rc1": jsonReply(map[string]any{
			"uuid": "rc1", "title": "R", "renter": map[string]any{"type": "plain", "value": "Jane"},
			"issue_date": "2026-12-01", "due_date": "2026-12-02", "responsible_user_uuid": "u1",
			"references": []any{}, "attachments": []any{}, "tags": []string{"keep"}, "notify": false}),
		"PUT rental-management/rental-case/rc1": noContent,
	}
}

var rentalCreateArgs = []string{"rental-cases", "create", "--title", "R", "--renter", "plain:Jane", "--object", "o1",
	"--issue-date", "2026-12-01", "--due-date", "2026-12-02", "--responsible", "u1"}

func TestRentalCreateReportsSkippedObjects(t *testing.T) {
	api := newRecAPI(t, rentalRoutes(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location-UUID", "rc9")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"skipped_object_uuids":["o2","o3"]}`))
	}))
	r := run(t, api.env(t), "", append(rentalCreateArgs, "--tag", "loan", "--notify")...)
	if r.code != exitcode.Partial {
		t.Fatalf("exit %d, want partial: %s %s", r.code, r.out, r.err)
	}
	out := r.json(t).(map[string]any)
	if out["uuid"] != "rc9" || len(out["skipped_object_uuids"].([]any)) != 2 {
		t.Errorf("output: %s", r.out)
	}
	if !strings.Contains(r.err, "o2, o3") {
		t.Errorf("stderr: %s", r.err)
	}
	if _, body := api.last(); !strings.Contains(body, `"tags":["loan"]`) || !strings.Contains(body, `"notify":true`) {
		t.Errorf("body %s", body)
	}
}

func TestRentalCreateWithoutSkipped(t *testing.T) {
	api := newRecAPI(t, rentalRoutes(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location-UUID", "rc9")
		w.WriteHeader(http.StatusCreated)
	}))
	r := run(t, api.env(t), "", rentalCreateArgs...)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	out := r.json(t).(map[string]any)
	if out["uuid"] != "rc9" || len(out["skipped_object_uuids"].([]any)) != 0 {
		t.Errorf("output: %s", r.out)
	}
}

func TestRentalUpdateTagsAndNotify(t *testing.T) {
	api := newRecAPI(t, rentalRoutes(nil))
	env := api.env(t)
	r := run(t, env, "", "rental-cases", "update", "rc1", "--comment", "x")
	if _, body := api.last(); r.code != 0 || !strings.Contains(body, `"tags":["keep"]`) {
		t.Errorf("tags must be kept: exit %d %s %s", r.code, body, r.err)
	}
	r = run(t, env, "", "rental-cases", "update", "rc1", "--clear-tags", "--notify")
	if _, body := api.last(); r.code != 0 || !strings.Contains(body, `"tags":[]`) || !strings.Contains(body, `"notify":true`) {
		t.Errorf("clear tags + notify: exit %d %s %s", r.code, body, r.err)
	}
}

func TestUsersListPagedWithFilter(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET user-list": func(w http.ResponseWriter, r *http.Request) {
			p := r.URL.Query().Get("page")
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{{"uuid": "u" + p}}, "total": 2})
		},
	})
	env := api.env(t)
	r := run(t, env, "", "users", "list", "--filter", "lastname like Miller", "--sort", "lastname", "--order", "desc")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	req, _ := api.last()
	dec, _ := urlDecode(req)
	needQuery(t, dec, "filter[lastname][like][]=Miller", "sort_by=lastname", "order=desc")

	r = run(t, env, "", "users", "list", "--all", "--per-page", "1")
	if lines := strings.Split(strings.TrimSpace(r.out), "\n"); r.code != 0 || len(lines) != 2 {
		t.Fatalf("--all: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if r = run(t, env, "", "users", "list", "--sort", "nope"); r.code != exitcode.Usage {
		t.Errorf("bad sort: exit %d", r.code)
	}
}

func TestPersonsFilterAndQuickSearch(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET persons": jsonReply(map[string]any{"items": []map[string]any{{"person_uuid": "p1"}}, "total": 1}),
	})
	env := api.env(t)
	r := run(t, env, "", "persons", "list", "--filter", "email like @acme.com")
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	req, _ := api.last()
	dec, _ := urlDecode(req)
	needQuery(t, dec, "filter[email][like][]=@acme.com")

	r = run(t, env, "", "persons", "list", "--quick-search", "Jane Miller")
	req, _ = api.last()
	dec, _ = urlDecode(req)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.err)
	}
	needQuery(t, dec, "quick_search=Jane Miller")

	if r = run(t, env, "", "persons", "list", "--quick-search", "x", "--filter", "a = b"); r.code != exitcode.Usage {
		t.Errorf("quick-search with filter: exit %d", r.code)
	}
}

func TestFilesListPaged(t *testing.T) {
	api := newRecAPI(t, map[string]func(http.ResponseWriter, *http.Request){
		"GET files": jsonReply(map[string]any{"items": []map[string]any{{"uuid": "f1", "name": "a.pdf"}}, "page": 1, "per_page": 50, "total": 1}),
	})
	r := run(t, api.env(t), "", "files", "list", "--filter", "name like a", "--per-page", "20")
	if r.code != 0 || r.json(t).([]any)[0].(map[string]any)["uuid"] != "f1" {
		t.Fatalf("exit %d: %s %s", r.code, r.out, r.err)
	}
	req, _ := api.last()
	dec, _ := urlDecode(req)
	needQuery(t, dec, "filter[name][like][]=a", "per_page=20")
	if r = run(t, api.env(t), "", "files", "list", "--sort", "name"); r.code != exitcode.Usage {
		t.Errorf("files cannot be sorted: exit %d", r.code)
	}
}

func urlDecode(s string) (string, error) {
	u, err := url.QueryUnescape(s)
	return u, err
}
