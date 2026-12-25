package uimanager

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	proxy "github.com/DavidCarliez/cover/internal/uiproxy"
)

func TestSubscriptionSyncReviewApplyAndRollback(t *testing.T) {
	var mu sync.Mutex
	body := `{"schema":"cover.rules/v1","revision":"r1","rules":[{"value":"from-sub"}]}`
	etag := `"v1"`
	sets := 0
	conditional := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		currentBody, currentTag := body, etag
		if r.Header.Get("If-None-Match") == currentTag {
			conditional++
			mu.Unlock()
			w.WriteHeader(http.StatusNotModified)
			return
		}
		sets++
		mu.Unlock()
		w.Header().Set("ETag", currentTag)
		_, _ = io.WriteString(w, currentBody)
	}))
	defer server.Close()
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	do := func(q request) {
		t.Helper()
		if _, err := m.execute(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	do(request{Action: "subscription", Subscription: RuleSubscription{ID: "words", Name: "Words", URL: server.URL, Enabled: true, IntervalHours: 24}})
	do(request{Action: "syncSubscription", ID: "words"})
	if len(m.cfg.Subscriptions) != 1 || !m.cfg.Subscriptions[0].HasPending || len(m.cfg.Subscriptions[0].Rules) != 0 {
		t.Fatalf("pending subscription = %+v", m.cfg.Subscriptions)
	}
	if len(m.cfg.effectiveRulesWith(nil)) != 0 {
		t.Fatal("pending subscription affected effective rules")
	}
	// Identical ETag gets a 304 and leaves the pending update intact.
	do(request{Action: "syncSubscription", ID: "words"})
	if conditional != 1 || sets != 1 {
		t.Fatalf("conditional=%d sets=%d", conditional, sets)
	}
	if !m.cfg.Subscriptions[0].HasPending {
		t.Fatal("304 cleared pending update")
	}
	do(request{Action: "applySubscription", ID: "words"})
	if got := m.cfg.effectiveRulesWith(nil); !slices.Equal(got, []proxy.Rule{{Value: "from-sub"}}) {
		t.Fatalf("effective after apply = %+v", got)
	}
	mu.Lock()
	body = `[{"value":"replacement"}]`
	etag = `"v2"`
	mu.Unlock()
	do(request{Action: "syncSubscription", ID: "words"})
	if !m.cfg.Subscriptions[0].HasPending {
		t.Fatal("new rules were not pending")
	}
	do(request{Action: "applySubscription", ID: "words"})
	if got := m.cfg.effectiveRulesWith(nil); !slices.Equal(got, []proxy.Rule{{Value: "replacement"}}) {
		t.Fatalf("effective after replacement = %+v", got)
	}
	do(request{Action: "rollbackSubscription", ID: "words"})
	if got := m.cfg.effectiveRulesWith(nil); !slices.Equal(got, []proxy.Rule{{Value: "from-sub"}}) {
		t.Fatalf("effective after rollback = %+v", got)
	}
	sub := m.cfg.Subscriptions[0]
	sub.Enabled = false
	do(request{Action: "subscription", Subscription: sub})
	if len(m.cfg.effectiveRulesWith(nil)) != 0 {
		t.Fatal("disabled subscription stayed effective")
	}
	if _, present := m.state()["subscriptions"]; !present {
		t.Fatal("state omitted subscriptions")
	}
}

func TestParseSubscriptionRules(t *testing.T) {
	cases := []struct {
		name, body string
		want       []proxy.Rule
	}{
		{"schema", `{"schema":"cover.rules/v1","revision":"r","rules":[{"value":"one"}]}`, []proxy.Rule{{Value: "one"}}},
		{"array", `[{"value":"two","ignoreCase":true}]`, []proxy.Rule{{Value: "two", IgnoreCase: true}}},
		{"text", "alpha\n# comment\n beta \n", []proxy.Rule{{Value: "alpha"}, {Value: "beta"}}},
	}
	for _, tc := range cases {
		got, _, err := parseSubscriptionRules([]byte(tc.body))
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("%s: %+v %v", tc.name, got, err)
		}
	}
	if _, _, err := parseSubscriptionRules([]byte(`{"schema":"other","rules":[]}`)); err == nil {
		t.Fatal("unknown schema accepted")
	}
}
