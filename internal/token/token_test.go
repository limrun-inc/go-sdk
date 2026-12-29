package token

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
)

func TestHTTPClientSendsTheTokenOnlyWhereARequestCarriesOne(t *testing.T) {
	var got []string
	record := func(w http.ResponseWriter, r *http.Request) { got = append(got, r.Header.Get("Authorization")) }
	storage := httptest.NewServer(http.HandlerFunc(record))
	defer storage.Close()
	// Another host name for the same server, because a redirect within one host keeps the header.
	storageURL := strings.Replace(storage.URL, "127.0.0.1", "localhost", 1)
	instance := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		record(w, r)
		target := storageURL
		if r.URL.Path == "/userinfo" {
			target = strings.Replace(storageURL, "http://", "http://user:pass@", 1)
		}
		http.Redirect(w, r, target, http.StatusFound)
	}))
	defer instance.Close()

	client := HTTPClient(nil, func(context.Context) (string, error) { return "fresh", nil })
	for _, request := range []struct{ path, authorization string }{
		{"/", "Bearer expired"},
		{"/", ""},
		{"/userinfo", "Bearer expired"},
	} {
		req, err := http.NewRequest(http.MethodGet, instance.URL+request.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if request.authorization != "" {
			req.Header.Set("Authorization", request.authorization)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if want := "Bearer fresh||||Bearer fresh|Basic dXNlcjpwYXNz"; strings.Join(got, "|") != want {
		t.Errorf("Authorization headers = %q, want %q", strings.Join(got, "|"), want)
	}
}

func TestASourceThatGivesNoTokenFails(t *testing.T) {
	sources := map[string]Source{
		"empty":      func(context.Context) (string, error) { return "", nil },
		"line break": func(context.Context) (string, error) { return "fresh\n", nil },
		"hangs":      func(ctx context.Context) (string, error) { <-ctx.Done(); return "", ctx.Err() },
	}
	for name, source := range sources {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				if _, err := Current(context.Background(), "", source); err == nil {
					t.Error("the source gave no usable token, want an error")
				}
			})
		})
	}
}
