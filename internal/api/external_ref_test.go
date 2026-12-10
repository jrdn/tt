package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jrdn/tt/internal/db"
	"github.com/jrdn/tt/internal/task"
)

// refStore overrides FindByExternalRef so a test can make the store fail in
// a way the real one does not: the embedded interface supplies every other
// method.
type refStore struct {
	task.Store
	err error
}

func (s refStore) FindByExternalRef(ctx context.Context, source, externalID string) (*task.Task, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.Store.FindByExternalRef(ctx, source, externalID)
}

func newRefMux(t *testing.T, store task.Store) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	(&Server{Resolve: func(*http.Request) (task.Store, error) { return store, nil }}).Register(mux, "/api")
	return mux
}

func getRef(t *testing.T, mux *http.ServeMux, source, externalID string) *httptest.ResponseRecorder {
	t.Helper()
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, httptest.NewRequest("GET", "/api/external-refs/"+source+"/"+externalID, nil))
	return res
}

func newRefStore(t *testing.T) task.Store {
	t.Helper()
	d, err := db.OpenPath(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return task.NewSQLStore(d)
}

// TestFindExternalRefMissDoesNotLeakDriverError keeps the lookup miss on the
// same footing as every other miss in this API: a message written for a
// person, not the driver's "sql: no rows in result set".
func TestFindExternalRefMissDoesNotLeakDriverError(t *testing.T) {
	store := newRefStore(t)
	ctx := context.Background()
	tsk, err := store.Create(ctx, "imported", task.CreateOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertExternalRef(ctx, tsk.ID, "linear", "ENG-1", nil); err != nil {
		t.Fatal(err)
	}
	mux := newRefMux(t, store)

	res := getRef(t, mux, "linear", "ENG-999")
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", res.Code, res.Body)
	}
	body := res.Body.String()
	if strings.Contains(body, "sql:") {
		t.Errorf("404 body leaks the driver error: %s", body)
	}
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.Contains(payload.Error, "linear/ENG-999") {
		t.Errorf("error = %q, want it to name the missing ref", payload.Error)
	}

	// A hit still returns the task.
	res = getRef(t, mux, "linear", "ENG-1")
	if res.Code != http.StatusOK {
		t.Fatalf("hit status = %d, want 200: %s", res.Code, res.Body)
	}
	var got task.Task
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode hit: %v", err)
	}
	if got.ID != tsk.ID {
		t.Errorf("hit returned %s, want %s", got.ID, tsk.ID)
	}
}

// TestFindExternalRefKeepsWrappedNoRows covers a store that wraps the
// sentinel rather than returning it bare, which is what errors.Is is for.
func TestFindExternalRefKeepsWrappedNoRows(t *testing.T) {
	store := refStore{Store: newRefStore(t), err: fmt.Errorf("lookup: %w", sql.ErrNoRows)}
	res := getRef(t, newRefMux(t, store), "github", "999999")
	if res.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", res.Code, res.Body)
	}
	if strings.Contains(res.Body.String(), "sql:") {
		t.Errorf("404 body leaks the driver error: %s", res.Body)
	}
}

// TestFindExternalRefRealFailureIsNot404 keeps a genuine store failure off
// the 404 path: a client that retries on "not found" must not be told a
// broken database is a missing ref.
func TestFindExternalRefRealFailureIsNot404(t *testing.T) {
	store := refStore{Store: newRefStore(t), err: errors.New("connection refused")}
	res := getRef(t, newRefMux(t, store), "github", "999999")
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500: %s", res.Code, res.Body)
	}
}
