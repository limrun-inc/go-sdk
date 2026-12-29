package token

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
		http.Redirect(w, r, storageURL, http.StatusFound)
	}))
	defer instance.Close()

	client := HTTPClient(nil, func(context.Context) (string, error) { return "fresh", nil })
	for _, authorization := range []string{"Bearer expired", ""} {
		req, err := http.NewRequest(http.MethodGet, instance.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if want := "Bearer fresh|||"; strings.Join(got, "|") != want {
		t.Errorf("Authorization headers = %q, want %q", strings.Join(got, "|"), want)
	}
}
