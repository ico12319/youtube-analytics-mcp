package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
	"google.golang.org/api/youtubeanalytics/v2"
)

type api struct {
	channelID string
	data      *youtube.Service
	stats     *youtubeanalytics.Service
}

func services(ctx context.Context, h *http.Client, channelID string) (*api, error) {
	h.Timeout = 40 * time.Second
	opt := option.WithHTTPClient(h)
	d, err := youtube.NewService(ctx, opt)
	if err != nil {
		return nil, errors.New("cannot create YouTube Data client")
	}
	a, err := youtubeanalytics.NewService(ctx, opt)
	if err != nil {
		return nil, errors.New("cannot create YouTube Analytics client")
	}
	return &api{data: d, stats: a, channelID: channelID}, nil
}

// Keep request URLs, OAuth responses and third-party error bodies out of MCP output.
func apiError(op string, err error) error {
	var g *googleapi.Error
	if errors.As(err, &g) {
		switch g.Code {
		case 403:
			return fmt.Errorf("%s denied (403). Check API activation, read permissions, quota and data availability", op)
		case 401:
			return errors.New("YouTube authorization expired. Run auth again")
		default:
			return fmt.Errorf("%s failed (HTTP %d)", op, g.Code)
		}
	}
	return fmt.Errorf("%s unavailable. Check network and run auth again if consent expired", op)
}

func (a *api) channel(ctx context.Context) (*youtube.Channel, error) {
	res, err := a.data.Channels.List([]string{"snippet", "statistics", "contentDetails"}).Mine(true).Context(ctx).Do()
	if err != nil {
		return nil, apiError("YouTube Data API channel lookup", err)
	}
	return selectChannel(res.Items, a.channelID)
}

var channelPattern = regexp.MustCompile(`^UC[A-Za-z0-9_-]{22}$`)

// During sign-in an unpinned profile may select a single unambiguous channel.
// Once stored, every request uses that verified ID.
func selectChannel(channels []*youtube.Channel, expected string) (*youtube.Channel, error) {
	if len(channels) == 0 {
		return nil, errors.New("no YouTube channel returned. Run auth with a channel owner account")
	}
	if expected == "" && len(channels) > 1 {
		return nil, errors.New("multiple channels returned. Set YOUTUBE_CHANNEL_ID to the desired channel and run auth again")
	}
	for _, c := range channels {
		if channelPattern.MatchString(c.Id) && (expected == "" || c.Id == expected) {
			return c, nil
		}
	}
	return nil, errors.New("Google did not return the requested channel. Check YOUTUBE_CHANNEL_ID and choose its owner and channel during auth")
}

type page struct {
	PageToken string `json:"page_token,omitempty" jsonschema:"Next page token from a previous call"`
}
type commentsArgs struct {
	VideoID   string `json:"video_id" jsonschema:"Video ID from the authorized channel"`
	PageToken string `json:"page_token,omitempty"`
}

var videoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")

type result = map[string]any

func (a *api) overview(ctx context.Context, _ struct{}) (result, error) {
	c, err := a.channel(ctx)
	if err != nil {
		return nil, err
	}
	return result{"id": c.Id, "title": c.Snippet.Title, "statistics": c.Statistics}, nil
}
func (a *api) videos(ctx context.Context, p page) (result, error) {
	c, err := a.channel(ctx)
	if err != nil {
		return nil, err
	}
	q := a.data.PlaylistItems.List([]string{"contentDetails"}).PlaylistId(c.ContentDetails.RelatedPlaylists.Uploads).MaxResults(50)
	if p.PageToken != "" {
		q.PageToken(p.PageToken)
	}
	r, err := q.Context(ctx).Do()
	if err != nil {
		return nil, apiError("Uploads", err)
	}
	ids := []string{}
	for _, v := range r.Items {
		ids = append(ids, v.ContentDetails.VideoId)
	}
	videos := []result{}
	if len(ids) > 0 {
		v, err := a.data.Videos.List([]string{"snippet", "contentDetails", "statistics", "status"}).Id(ids...).Context(ctx).Do()
		if err != nil {
			return nil, apiError("Video metadata", err)
		}
		for _, item := range v.Items {
			if item.Snippet.ChannelId == a.channelID {
				videos = append(videos, result{"id": item.Id, "title": item.Snippet.Title, "published_at": item.Snippet.PublishedAt, "duration": item.ContentDetails.Duration, "visibility": item.Status.PrivacyStatus, "statistics": item.Statistics})
			}
		}
	}
	return result{"videos": videos, "next_page_token": r.NextPageToken}, nil
}
func (a *api) comments(ctx context.Context, p commentsArgs) (result, error) {
	if !videoID.MatchString(p.VideoID) {
		return nil, errors.New("invalid YouTube video ID")
	}
	v, err := a.data.Videos.List([]string{"snippet"}).Id(p.VideoID).Context(ctx).Do()
	if err != nil {
		return nil, apiError("Video lookup", err)
	}
	if len(v.Items) != 1 || v.Items[0].Snippet.ChannelId != a.channelID {
		return nil, errors.New("expected an upload from the authorized channel")
	}
	q := a.data.CommentThreads.List([]string{"snippet"}).VideoId(p.VideoID).MaxResults(50).TextFormat("plainText")
	if p.PageToken != "" {
		q.PageToken(p.PageToken)
	}
	r, err := q.Context(ctx).Do()
	if err != nil {
		return nil, apiError("Comments", err)
	}
	rows := []result{}
	for _, thread := range r.Items {
		c := thread.Snippet.TopLevelComment.Snippet
		rows = append(rows, result{"text": c.TextDisplay, "published_at": c.PublishedAt, "likes": c.LikeCount, "replies": thread.Snippet.TotalReplyCount})
	}
	return result{"comments": rows, "next_page_token": r.NextPageToken}, nil
}

type dates struct {
	Start string `json:"start_date" jsonschema:"Inclusive YYYY-MM-DD in YouTube Pacific time"`
	End   string `json:"end_date" jsonschema:"Inclusive YYYY-MM-DD in YouTube Pacific time"`
	Video string `json:"video_id,omitempty" jsonschema:"Optional single video ID. Required for retention. Omit for comparison."`
}

const basic = "views,engagedViews,estimatedMinutesWatched,averageViewDuration,averageViewPercentage,likes,comments,shares,subscribersGained,subscribersLost"

type report struct{ description, dimension, metrics string }

var reports = map[string]report{
	"get_video_analytics":       {"Totals for one video or the channel. Duration is seconds.", "", basic},
	"get_channel_trends":        {"Daily views, watch time, interactions and subscribers.", "day", basic},
	"get_subscriber_growth":     {"Daily subscribers gained and lost.", "day", "subscribersGained,subscribersLost"},
	"compare_videos":            {"Top 200 channel videos by views. Join the video IDs with list_videos.", "video", basic},
	"get_audience_retention":    {"One video. Position and audience watch ratio are fractions. Rewatches can exceed 1.", "elapsedVideoTimeRatio", "audienceWatchRatio,relativeRetentionPerformance"},
	"get_traffic_sources":       {"Traffic sources by view count and watch minutes.", "insightTrafficSourceType", "views,engagedViews,estimatedMinutesWatched"},
	"get_audience_demographics": {"Viewer percentage by age group and gender when available.", "ageGroup,gender", "viewerPercentage"},
	"get_countries":             {"Views and watch minutes by country.", "country", "views,estimatedMinutesWatched"},
}

func (p dates) validate(r report) error {
	for _, s := range []string{p.Start, p.End} {
		if _, err := time.Parse(time.DateOnly, s); err != nil {
			return errors.New("use YYYY-MM-DD dates")
		}
	}
	if p.Start > p.End {
		return errors.New("start_date must be on or before end_date")
	}
	if p.Video != "" && !videoID.MatchString(p.Video) {
		return errors.New("invalid video_id")
	}
	if r.dimension == "elapsedVideoTimeRatio" && p.Video == "" {
		return errors.New("retention requires one video_id")
	}
	if r.dimension == "video" && p.Video != "" {
		return errors.New("omit video_id to compare uploads")
	}
	return nil
}
func (a *api) report(ctx context.Context, r report, p dates) (result, error) {
	if err := p.validate(r); err != nil {
		return nil, err
	}
	q := a.stats.Reports.Query().Ids("channel==" + a.channelID).StartDate(p.Start).EndDate(p.End).Metrics(r.metrics)
	if r.dimension != "" {
		q.Dimensions(r.dimension)
	}
	if r.dimension == "video" {
		q.Sort("-views").MaxResults(200)
	}
	if p.Video != "" {
		q.Filters("video==" + p.Video)
	}
	v, err := q.Context(ctx).Do()
	if err != nil {
		return nil, apiError("YouTube Analytics", err)
	}
	if v.Errors != nil {
		return nil, errors.New("YouTube Analytics returned a report error")
	}
	columns := []string{}
	for _, h := range v.ColumnHeaders {
		columns = append(columns, h.Name)
	}
	return result{"requested": p, "columns": columns, "rows": v.Rows}, nil
}
