package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Aayush9029/tmail/internal/api"
	"github.com/Aayush9029/tmail/internal/config"
)

func serve(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s.URL
}

func TestActiveDomainReportsEmptyMailTM(t *testing.T) {
	body := `{"hydra:totalItems":0,"hydra:member":[]}`
	url := serve(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) })

	if _, err := activeDomain(api.NewAt(url)); !errors.Is(err, errNoDomains) {
		t.Fatalf("got %v, want errNoDomains", err)
	}

	body = `{"hydra:member":[{"domain":"off.test","isActive":false},{"domain":"on.test","isActive":true}]}`
	if d, err := activeDomain(api.NewAt(url)); err != nil || d != "on.test" {
		t.Fatalf("got %q, %v", d, err)
	}
}

func TestGrabMailInboxLifecycle(t *testing.T) {
	const inbox = "secret@grabmail.io"
	stored, limited := true, false
	url := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("address") != inbox && q.Get("mailbox") != inbox {
			t.Errorf("%s %s did not name the inbox", r.Method, r.URL)
		}
		switch {
		case r.URL.Path == "/mailbox" && stored:
			fmt.Fprint(w, `{"alias":"public@alias.test","messages":[{"id":"M1","from":"a@b.test","from_name":null,"subject":"Code","date":"2026-12-27T00:08:15+00:00","seen":false}]}`)
		case r.URL.Path == "/mailbox":
			fmt.Fprint(w, `{"alias":"public@alias.test","messages":[]}`)
		case r.Method == "GET" && !limited:
			limited = true
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		case r.Method == "GET":
			fmt.Fprint(w, `{"id":"M1","from":"a@b.test","subject":"Code","date":"2026-12-27T00:08:15+00:00","text":"code 123","html":null}`)
		case r.Method == "DELETE":
			stored = false
			fmt.Fprint(w, `{"deleted":true,"id":"M1"}`)
		}
	})

	acct, err := createGrabMail(api.NewGrabMailAt(url, inbox))
	if err != nil {
		t.Fatal(err)
	}
	if acct.Provider != config.GrabMail || acct.ID != inbox || acct.Address != "public@alias.test" {
		t.Fatalf("unexpected account: %+v", acct)
	}

	var box mailbox = api.NewGrabMailAt(url, acct.ID)
	msgs, err := box.ListMessages()
	if err != nil || len(msgs) != 1 || msgs[0].Seen {
		t.Fatalf("unexpected messages: %+v, %v", msgs, err)
	}
	msg, err := box.GetMessage(msgs[0].ID)
	if err != nil || msg.Text != "code 123" || len(msg.HTML) != 0 {
		t.Fatalf("unexpected message: %+v, %v", msg, err)
	}
	if err := box.Delete(); err != nil || stored {
		t.Fatalf("message still stored: %v, %v", stored, err)
	}
}
