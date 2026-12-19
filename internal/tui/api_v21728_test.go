package tui

import (
	"net/http"
	"testing"
)

func TestPersonsSearchUsesQuickSearch(t *testing.T) {
	f := newFakeAPI(t)
	f.extra = map[string]http.HandlerFunc{
		"GET persons": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"items":[{"person_uuid":"p1","first_name":"Ada","last_name":"Lovelace"}],"page":1,"per_page":50,"total":1}`))
		},
	}
	d := newDriver(t, &fakeDeps{url: f.srv.URL, loggedIn: true})
	d.key("4")
	d.expect("Ada")
	d.key("s", "Ada Lovelace", "enter")
	d.expect("Lovelace")
	if !calledWith(f, "GET persons?", "quick_search=Ada+Lovelace") && !calledWith(f, "GET persons?", "quick_search=Ada%20Lovelace") {
		t.Errorf("no server-side quick_search: %v", f.calls)
	}
}

func TestFilesAreServerPaged(t *testing.T) {
	f := newFakeAPI(t)
	f.extra = map[string]http.HandlerFunc{
		"GET files": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"items":[{"uuid":"f1","name":"invoice.pdf","type":"application/pdf","size":10,"created_at":"2026-01-01"}],"page":1,"per_page":50,"total":120}`))
		},
	}
	d := newDriver(t, &fakeDeps{url: f.srv.URL, loggedIn: true})
	d.key("8")
	d.expect("invoice.pdf", "120 files")
	if !calledWith(f, "GET files?", "page=1") {
		t.Errorf("files not requested with paging: %v", f.calls)
	}
}

func TestObjectHistoryUsesPagedEndpoint(t *testing.T) {
	f := newFakeAPI(t)
	f.extra = map[string]http.HandlerFunc{
		"GET object/o1/paged-history": func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"items":[{"type":"asset","event_name":"asset.created"}],"page":1,"per_page":100,"has_more":false}`))
		},
	}
	d := newDriver(t, &fakeDeps{url: f.srv.URL, loggedIn: true})
	d.key("1")
	d.expect("Laptop Dell")
	d.key("h")
	d.expect("asset.created")
}
