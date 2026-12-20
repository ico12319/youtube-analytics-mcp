package main

import (
	"strings"
	"testing"

	"google.golang.org/api/youtube/v3"
)

func TestDesktopClient(t *testing.T) {
	for _, input := range []string{"{", "{}", `{"web":{"client_id":"example.apps.googleusercontent.com","client_secret":"example"}}`, `{"installed":{"client_id":"example.apps.googleusercontent.com"}}`} {
		if _, err := parseDesktop([]byte(input)); err == nil {
			t.Errorf("accepted invalid OAuth input %s", input)
		}
	}
	c, err := parseDesktop([]byte(`{"installed":{"client_id":"example.apps.googleusercontent.com","client_secret":"example","refresh_token":"ignore","token_uri":"https://example.invalid"}}`))
	if err != nil {
		t.Fatal(err)
	}
	cfg := c.config()
	if c.Refresh != "" || cfg.Endpoint.TokenURL != "https://oauth2.googleapis.com/token" {
		t.Fatal("untrusted endpoint or token used")
	}
	if strings.Join(cfg.Scopes, ",") != "https://www.googleapis.com/auth/youtube.readonly,https://www.googleapis.com/auth/yt-analytics.readonly" {
		t.Fatal("unexpected OAuth permissions")
	}
}

func TestReportInputs(t *testing.T) {
	for _, tc := range []struct {
		name, start, end, id string
		ok                   bool
	}{
		{"get_audience_retention", "2026-12-01", "2026-12-01", "abcdefghijk", true},
		{"get_audience_retention", "2026-12-01", "2026-12-02", "", false},
		{"get_video_analytics", "2026-12-01", "2026-12-02", "-abcdefghij", true},
		{"get_video_analytics", "2026-12-01", "2026-12-02", "abcdefghijk;country==BG", false},
		{"compare_videos", "2026-12-01", "2026-12-02", "abcdefghijk", false},
		{"compare_videos", "2026-12-01", "2026-12-02", "", true},
		{"get_channel_trends", "2026-12-10", "2026-12-02", "", false},
		{"get_channel_trends", "2026-02-29", "2026-12-02", "", false},
	} {
		got := dates{Start: tc.start, End: tc.end, Video: tc.id}.validate(reports[tc.name])
		if (got == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}
func TestToolRegistration(t *testing.T) {
	// Construct schemas only. No transport, login, Keychain or API calls.
	if server(&api{}) == nil {
		t.Fatal("missing server")
	}
}

func TestSelectChannel(t *testing.T) {
	first := &youtube.Channel{Id: "UC" + strings.Repeat("a", 22)}
	second := &youtube.Channel{Id: "UC" + strings.Repeat("_", 22)}
	both := []*youtube.Channel{first, second}
	for _, tc := range []struct {
		name  string
		items []*youtube.Channel
		pin   string
		want  *youtube.Channel
	}{
		{"auto single", both[:1], "", first},
		{"explicit second", both, second.Id, second},
		{"wrong owner", both[:1], second.Id, nil},
		{"ambiguous", both, "", nil},
		{"empty", nil, "", nil},
		{"invalid channel", []*youtube.Channel{{Id: "@handle"}}, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := selectChannel(tc.items, tc.pin)
			if got != tc.want || (err != nil) != (tc.want == nil) {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}
