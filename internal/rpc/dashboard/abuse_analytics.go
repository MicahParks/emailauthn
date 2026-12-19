package dashboard

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
	"github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1/dashboardv1connect"
	"github.com/MicahParks/emailauthn/gen/sqlc"
	"github.com/MicahParks/emailauthn/internal/apierr"
	"github.com/MicahParks/emailauthn/internal/resource"
)

const (
	maxAnalyticsRange = 366 * 24 * time.Hour
	maxHourlyRange    = 14 * 24 * time.Hour
)

type AnalyticsServer struct {
	*Deps
}

var _ dashboardv1connect.AnalyticsServiceHandler = (*AnalyticsServer)(nil)

func (s *AnalyticsServer) GetAnalytics(ctx context.Context, req *dashboardv1.GetAnalyticsRequest) (*dashboardv1.GetAnalyticsResponse, error) {
	scope, _, err := s.projectNamed(ctx, resource.Project, req.GetParent(), Viewer)
	if err != nil {
		return nil, err
	}
	step, bucket := 24*time.Hour, "day"
	if req.GetInterval() == dashboardv1.AnalyticsInterval_ANALYTICS_INTERVAL_HOUR {
		step, bucket = time.Hour, "hour"
	}
	end := s.Identities.Now().UTC().Truncate(step).Add(step)
	if req.HasEndTime() {
		end = req.GetEndTime().AsTime().UTC()
	}
	start := end.Add(-30 * 24 * time.Hour)
	if req.HasStartTime() {
		start = req.GetStartTime().AsTime().UTC()
	}
	start = start.Truncate(step)
	limit := maxAnalyticsRange
	if step == time.Hour {
		limit = maxHourlyRange
	}
	if !end.After(start) || end.Sub(start) > limit {
		return nil, apierr.InvalidArgument("the time range must be positive and at most %d days for this interval", int(limit.Hours()/24))
	}
	rows, err := s.DB.AnalyticsPoints(ctx, sqlc.AnalyticsPointsParams{Bucket: bucket, ProjectID: &scope.Project.ID, StartTime: start, EndTime: end})
	if err != nil {
		return nil, fmt.Errorf("load analytics: %w", err)
	}
	byBucket := make(map[int64]sqlc.AnalyticsPointsRow, len(rows))
	for _, row := range rows {
		byBucket[row.Bucket.UTC().Unix()] = row
	}
	var points []*dashboardv1.AnalyticsPoint
	var totals sqlc.AnalyticsPointsRow
	for t := start; t.Before(end); t = t.Add(step) {
		row := byBucket[t.Unix()]
		totals.ChallengesCreated += row.ChallengesCreated
		totals.VerifiedByCode += row.VerifiedByCode
		totals.VerifiedByLink += row.VerifiedByLink
		totals.ChallengesFailed += row.ChallengesFailed
		totals.ChallengesBlocked += row.ChallengesBlocked
		totals.UsersCreated += row.UsersCreated
		totals.SessionsCreated += row.SessionsCreated
		totals.EmailsSent += row.EmailsSent
		totals.EmailsBounced += row.EmailsBounced
		points = append(points, analyticsPoint(t, row))
	}
	summary, err := s.DB.AnalyticsSummary(ctx, sqlc.AnalyticsSummaryParams{ProjectID: &scope.Project.ID, StartTime: start, EndTime: end})
	if err != nil {
		return nil, fmt.Errorf("load analytics summary: %w", err)
	}
	totalUsers, err := s.DB.CountEndUsers(ctx, sqlc.CountEndUsersParams{ProjectID: scope.Project.ID})
	if err != nil {
		return nil, fmt.Errorf("count users: %w", err)
	}
	rate := 0.0
	if totals.ChallengesCreated > 0 {
		rate = float64(totals.VerifiedByCode+totals.VerifiedByLink) / float64(totals.ChallengesCreated)
	}
	return dashboardv1.GetAnalyticsResponse_builder{
		Points: points,
		Summary: dashboardv1.AnalyticsSummary_builder{
			Totals:             analyticsPoint(start, totals),
			VerificationRate:   proto.Float64(min(rate, 1)),
			MedianTimeToVerify: durationpb.New(time.Duration(summary.MedianTimeToVerifyMs * float64(time.Millisecond))),
			ActiveUsers:        proto.Int64(summary.ActiveUsers),
			TotalUsers:         proto.Int64(totalUsers),
		}.Build(),
	}.Build(), nil
}

func analyticsPoint(t time.Time, row sqlc.AnalyticsPointsRow) *dashboardv1.AnalyticsPoint {
	return dashboardv1.AnalyticsPoint_builder{
		Time:              timestamppb.New(t),
		ChallengesCreated: proto.Int64(row.ChallengesCreated),
		VerifiedByCode:    proto.Int64(row.VerifiedByCode),
		VerifiedByLink:    proto.Int64(row.VerifiedByLink),
		ChallengesFailed:  proto.Int64(row.ChallengesFailed),
		ChallengesBlocked: proto.Int64(row.ChallengesBlocked),
		UsersCreated:      proto.Int64(row.UsersCreated),
		SessionsCreated:   proto.Int64(row.SessionsCreated),
		EmailsSent:        proto.Int64(row.EmailsSent),
		EmailsBounced:     proto.Int64(row.EmailsBounced),
	}.Build()
}
