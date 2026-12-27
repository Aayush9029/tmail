package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const GrabMailURL = "https://grabmail.io/api/v1"

const grabMailDomain = "grabmail.io"

// GrabMail reads a keyless GrabMail inbox. Anyone who knows the inbox address
// can read it, so callers must show only the alias from Account.
type GrabMail struct {
	http    *http.Client
	baseURL string
	inbox   string
}

type grabMailbox struct {
	Alias    string            `json:"alias"`
	Messages []grabMailMessage `json:"messages"`
}

type grabMailMessage struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	FromName string `json:"from_name"`
	Subject  string `json:"subject"`
	Date     string `json:"date"`
	Seen     bool   `json:"seen"`
	Text     string `json:"text"`
	HTML     string `json:"html"`
}

func NewGrabMail(name string) *GrabMail {
	return NewGrabMailAt(GrabMailURL, name+"@"+grabMailDomain)
}

func NewGrabMailAt(baseURL, inbox string) *GrabMail {
	return &GrabMail{
		http:    &http.Client{Timeout: 15 * time.Second},
		baseURL: baseURL,
		inbox:   inbox,
	}
}

func (g *GrabMail) do(method, path string, query url.Values, out any) error {
	// The free tier allows one request per second per address, and reading a
	// message takes two.
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequest(method, g.baseURL+path+"?"+query.Encode(), nil)
		if err != nil {
			return err
		}
		resp, err := g.http.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}

		if resp.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			wait, err := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err == nil && wait <= 5 {
				time.Sleep(time.Duration(wait) * time.Second)
				continue
			}
		}
		if resp.StatusCode >= 400 {
			var e struct {
				Message string `json:"message"`
			}
			json.Unmarshal(body, &e)
			return fmt.Errorf("API error %d: %s", resp.StatusCode, e.Message)
		}
		return json.Unmarshal(body, out)
	}
}

func (g *GrabMail) mailbox() (*grabMailbox, error) {
	var box grabMailbox
	if err := g.do("GET", "/mailbox", url.Values{"address": {g.inbox}}, &box); err != nil {
		return nil, err
	}
	return &box, nil
}

func (g *GrabMail) Account() (*AccountInfo, error) {
	box, err := g.mailbox()
	if err != nil {
		return nil, err
	}
	if box.Alias == "" {
		return nil, fmt.Errorf("GrabMail returned no alias")
	}
	return &AccountInfo{ID: g.inbox, Address: box.Alias}, nil
}

func (g *GrabMail) ListMessages() ([]MessageSummary, error) {
	box, err := g.mailbox()
	if err != nil {
		return nil, err
	}
	msgs := make([]MessageSummary, len(box.Messages))
	for i, m := range box.Messages {
		msgs[i] = MessageSummary{
			ID:        m.ID,
			From:      MessageAddr{Address: m.From, Name: m.FromName},
			Subject:   m.Subject,
			CreatedAt: m.Date,
			Seen:      m.Seen,
		}
	}
	return msgs, nil
}

func (g *GrabMail) GetMessage(id string) (*MessageFull, error) {
	var m grabMailMessage
	if err := g.do("GET", "/message/"+url.PathEscape(id), url.Values{"mailbox": {g.inbox}}, &m); err != nil {
		return nil, err
	}
	msg := &MessageFull{
		ID:        m.ID,
		From:      MessageAddr{Address: m.From, Name: m.FromName},
		Subject:   m.Subject,
		Text:      m.Text,
		CreatedAt: m.Date,
		Seen:      true,
	}
	if m.HTML != "" {
		msg.HTML = []string{m.HTML}
	}
	return msg, nil
}

// Delete removes every stored message. GrabMail has no account to remove.
func (g *GrabMail) Delete() error {
	for {
		msgs, err := g.ListMessages()
		if err != nil {
			return err
		}
		if len(msgs) == 0 {
			return nil
		}
		for _, m := range msgs {
			var res struct {
				Deleted bool `json:"deleted"`
			}
			if err := g.do("DELETE", "/message/"+url.PathEscape(m.ID), url.Values{"mailbox": {g.inbox}}, &res); err != nil {
				return err
			}
			if !res.Deleted {
				return fmt.Errorf("GrabMail did not delete message %s", m.ID)
			}
		}
	}
}
