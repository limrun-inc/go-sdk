package build

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestEnvCalls(t *testing.T) {
	type request struct{ method, path, auth, body string }
	var got []request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = append(got, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), string(body)})
		if r.Method == http.MethodPost && string(body) == `{"set":["1A=x"]}` {
			http.Error(w, `{"message":"invalid env: invalid environment variable name \"1A\""}`, http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"names":["A","TOKEN"]}`))
	}))
	defer srv.Close()
	c := NewXcodeClient(srv.URL, "control")

	names, err := c.SetEnv(context.Background(), EnvUpdate{Set: []string{"TOKEN=secret"}, Unset: []string{"OLD"}, Clear: true})
	if err != nil || !slices.Equal(names, []string{"A", "TOKEN"}) {
		t.Fatalf("SetEnv = %v, %v", names, err)
	}
	if names, err = c.GetEnv(context.Background()); err != nil || len(names) != 2 {
		t.Fatalf("GetEnv = %v, %v", names, err)
	}
	if _, err = c.SetEnv(context.Background(), EnvUpdate{Set: []string{"1A=x"}}); err == nil {
		t.Fatal("a refused update returned no error")
	}
	want := []request{
		{http.MethodPost, "/env", "Bearer control", `{"set":["TOKEN=secret"],"unset":["OLD"],"clear":true}`},
		{http.MethodGet, "/env", "Bearer control", ""},
		{http.MethodPost, "/env", "Bearer control", `{"set":["1A=x"]}`},
	}
	if !slices.Equal(got, want) {
		t.Errorf("requests = %q, want %q", got, want)
	}
}
