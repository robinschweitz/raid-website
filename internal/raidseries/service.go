package raidseries

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"raid-website/internal/enhancepoints"
)

var (
	ErrNotFound               = errors.New("raid series not found")
	ErrInvalid                = errors.New("invalid raid series")
	ErrLeaderNotFound         = errors.New("raid series leader not found")
	ErrLeadersInvalid         = errors.New("raid series leaders must be listed once each, at least one")
	ErrSeriesRequired         = errors.New("raid series required")
	ErrScheduledStartRequired = errors.New("scheduled start required")
	ErrLocalTimeNonexistent   = errors.New("local occurrence does not exist")
	ErrLocalTimeAmbiguous     = errors.New("local occurrence is ambiguous")
	ErrScheduleRange          = errors.New("schedule exceeds representable calendar range")
	// ErrEnded: an ended series gets no new raids (FR-9.11).
	ErrEnded        = errors.New("raid series has ended")
	ErrPoolNotFound = errors.New("ep pool not found")
)

// Timezone is the one timezone of every series: the realm's server time (ADR 114).
const Timezone = "Europe/Berlin"

// MaxPlanWeeks bounds how far ahead raids are created (ten years); it only
// guards against runaway input, it is not a business limit (ADR 078).
const MaxPlanWeeks = 520

// Validate rejects incomplete configuration; there are no guild defaults.
func Validate(s *Series) error {
	if strings.TrimSpace(s.Name) == "" || s.RaidLeaderID <= 0 || len(s.Weekdays) == 0 || s.IntervalWeeks <= 0 {
		return ErrInvalid
	}
	seen := map[int]bool{}
	for _, day := range s.Weekdays {
		if day < 0 || day > 6 || seen[day] {
			return ErrInvalid
		}
		seen[day] = true
	}
	if len(s.StartTime) != 5 {
		return ErrInvalid
	}
	if _, err := time.Parse("15:04", s.StartTime); err != nil {
		return ErrInvalid
	}
	if s.PlanWeeksAhead < 0 || s.PlanWeeksAhead > MaxPlanWeeks {
		return ErrInvalid
	}
	if s.Timezone == "" || s.Timezone == "Local" {
		return ErrInvalid
	}
	if _, err := time.LoadLocation(s.Timezone); err != nil {
		return ErrInvalid
	}
	return nil
}

// Service validates configuration before repository writes.
type Service struct{ repo *Repo }

func NewService(repo *Repo) *Service { return &Service{repo: repo} }
func (s *Service) Save(ctx context.Context, series *Series) error {
	result, err := s.Configure(ctx, series.ID, Changes{Name: &series.Name, RaidLeaderID: &series.RaidLeaderID, Weekdays: &series.Weekdays, IntervalWeeks: &series.IntervalWeeks, StartTime: &series.StartTime, Timezone: &series.Timezone, PlanWeeksAhead: &series.PlanWeeksAhead, CatalogInstanceID: series.CatalogInstanceID, RaidSize: series.RaidSize})
	if err == nil {
		*series = *result
	}
	return err
}

// Changes contains only explicitly supplied configuration fields.
type Changes struct {
	// ActorID is the player making the change; it is written to the audit log.
	ActorID           int64
	CatalogInstanceID *string
	RaidSize          *int
	Name              *string
	NameTemplate      *string
	NextRaidNumber    *int
	RaidLeaderID      *int64
	// LeaderIDs replaces all raid leaders in order; it wins over RaidLeaderID (ADR 112).
	LeaderIDs      *[]int64
	Weekdays       *[]int
	IntervalWeeks  *int64
	StartTime      *string
	Timezone       *string
	PlanWeeksAhead *int
	// EPPoolID sets the EP pool; a pointer to 0 means "no pool" (ADR 113).
	EPPoolID *int64
	EPAward  *int
	// Ended ends the series (true) or resumes it (false) (ADR 137).
	Ended *bool
}

// Configure creates or patches configuration under the same writer reservation as archival.
func (s *Service) Configure(ctx context.Context, id int64, changes Changes) (*Series, error) {
	var result *Series
	err := s.repo.InTransaction(ctx, func(repo *Repo) error {
		var err error
		result, err = ConfigureIn(ctx, repo, id, changes)
		return err
	})
	return result, err
}

// ConfigureIn creates or patches a series with a repository bound to the
// caller's transaction, so the raid package can update the series' open raids
// in the same transaction (ADR 125).
func ConfigureIn(ctx context.Context, repo *Repo, id int64, changes Changes) (*Series, error) {
	var result *Series
	err := func() error {
		series := new(Series)
		var before *Series
		if id != 0 {
			var err error
			series, err = repo.Get(ctx, id)
			if err != nil {
				return err
			}
			snapshot := *series
			before = &snapshot
		}
		if changes.Name != nil {
			series.Name = *changes.Name
		}
		if changes.NameTemplate != nil {
			series.NameTemplate = *changes.NameTemplate
		}
		if changes.NextRaidNumber != nil {
			series.NextRaidNumber = *changes.NextRaidNumber
		}
		leaders, err := nextLeaders(series, changes)
		if err != nil {
			return err
		}
		series.RaidLeaderID = leaders[0]
		series.LeaderIDs = leaders
		if changes.Weekdays != nil {
			series.Weekdays = *changes.Weekdays
		}
		if changes.IntervalWeeks != nil {
			series.IntervalWeeks = *changes.IntervalWeeks
		}
		if changes.StartTime != nil {
			series.StartTime = *changes.StartTime
		}
		// The timezone is fixed; a sent value may only repeat it (ADR 114).
		if changes.Timezone != nil && *changes.Timezone != Timezone {
			return ErrInvalid
		}
		series.Timezone = Timezone
		if changes.PlanWeeksAhead != nil {
			series.PlanWeeksAhead = *changes.PlanWeeksAhead
		}
		if err := Validate(series); err != nil {
			return err
		}
		if changes.CatalogInstanceID != nil {
			series.CatalogInstanceID = changes.CatalogInstanceID
		}
		if changes.RaidSize != nil {
			series.RaidSize = changes.RaidSize
		}
		if err := repo.Catalog().ValidateAssociation(ctx, series.CatalogInstanceID, series.RaidSize); err != nil {
			return err
		}
		for _, leaderID := range series.LeaderIDs {
			if err := repo.RequireLeader(ctx, leaderID); err != nil {
				return err
			}
		}
		now := time.Now().UTC().Truncate(time.Microsecond)
		if id == 0 {
			series.CreatedAt = now
		}
		if changes.Ended != nil {
			if !*changes.Ended {
				series.EndedAt = nil
			} else if series.EndedAt == nil {
				series.EndedAt = &now
			}
		}
		series.UpdatedAt = now
		if err := repo.Save(ctx, series); err != nil {
			return err
		}
		if err := repo.ReplaceExtraLeaders(ctx, series.ID, series.LeaderIDs[1:]); err != nil {
			return err
		}
		if err := applyEP(ctx, repo, series, changes); err != nil {
			return err
		}
		action := "update"
		if id == 0 {
			action, before = "create", nil
		}
		if err := repo.Audit(ctx, changes.ActorID, series.ID, action, before, series); err != nil {
			return err
		}
		result = series
		return nil
	}()
	return result, err
}

// applyEP stores the pool and award a change supplies; a new series without
// them keeps the column defaults (the first pool, award 10).
func applyEP(ctx context.Context, repo *Repo, series *Series, changes Changes) error {
	if changes.EPPoolID == nil && changes.EPAward == nil {
		return repo.LoadEP(ctx, series)
	}
	if err := repo.LoadEP(ctx, series); err != nil {
		return err
	}
	if changes.EPPoolID != nil {
		series.EPPoolID = nil
		if *changes.EPPoolID != 0 {
			if err := repo.RequirePool(ctx, *changes.EPPoolID); err != nil {
				return err
			}
			poolID := *changes.EPPoolID
			series.EPPoolID = &poolID
		}
	}
	if changes.EPAward != nil {
		if !enhancepoints.ValidAward(*changes.EPAward) {
			return ErrInvalid
		}
		series.EPAward = *changes.EPAward
	}
	return repo.SetEP(ctx, series.ID, series.EPPoolID, series.EPAward)
}

// nextLeaders resolves the leader list after a change. A full list must hold
// each player once; changing only the first leader keeps the others.
func nextLeaders(series *Series, changes Changes) ([]int64, error) {
	if changes.LeaderIDs != nil {
		requested := *changes.LeaderIDs
		if len(requested) == 0 {
			return nil, ErrLeadersInvalid
		}
		seen := map[int64]bool{}
		for _, id := range requested {
			if id <= 0 || seen[id] {
				return nil, ErrLeadersInvalid
			}
			seen[id] = true
		}
		return append([]int64(nil), requested...), nil
	}
	first := series.RaidLeaderID
	if changes.RaidLeaderID != nil {
		first = *changes.RaidLeaderID
	}
	leaders := []int64{first}
	if len(series.LeaderIDs) > 1 {
		for _, id := range series.LeaderIDs[1:] {
			if id != first {
				leaders = append(leaders, id)
			}
		}
	}
	return leaders, nil
}

// NextOccurrence anchors eligible weeks to the current raid's local Monday.
// Calendar arithmetic uses UTC civil dates, never elapsed 168-hour DST weeks.
func NextOccurrence(s *Series, scheduledStart, now time.Time) (time.Time, error) {
	if err := Validate(s); err != nil {
		return time.Time{}, err
	}
	location, err := time.LoadLocation(s.Timezone)
	if err != nil {
		return time.Time{}, errors.Join(ErrInvalid, err)
	}
	clock, err := time.Parse("15:04", s.StartTime)
	if err != nil {
		return time.Time{}, errors.Join(ErrInvalid, err)
	}
	threshold := now
	if scheduledStart.After(threshold) {
		threshold = scheduledStart
	}
	local := scheduledStart.In(location)
	if local.Year() < 0 || local.Year() > 9999 || threshold.In(location).Year() > 9999 {
		return time.Time{}, ErrScheduleRange
	}
	anchor := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	anchor = anchor.AddDate(0, 0, -(int(local.Weekday())+6)%7)
	localThreshold := threshold.In(location)
	thresholdDate := time.Date(localThreshold.Year(), localThreshold.Month(), localThreshold.Day(), 0, 0, 0, 0, time.UTC)
	weeks := (thresholdDate.Unix() - anchor.Unix()) / 86400 / 7
	if weeks < 0 {
		weeks = 0
	}
	cycle := weeks / s.IntervalWeeks
	days := append([]int(nil), s.Weekdays...)
	sort.Slice(days, func(i, j int) bool { return (days[i]+6)%7 < (days[j]+6)%7 })
	for attempt := 0; attempt < 2; attempt++ {
		// RFC3339 storage requires a four-digit year. Check before AddDate's int conversion.
		last := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
		maxDays := (last.Unix() - anchor.Unix()) / 86400
		if cycle > 0 && s.IntervalWeeks > maxDays/7/cycle {
			return time.Time{}, ErrScheduleRange
		}
		offsetDays := int64(0)
		if cycle > 0 {
			offsetDays = cycle * s.IntervalWeeks * 7
		}
		week := anchor.AddDate(0, 0, int(offsetDays))
		for _, day := range days {
			date := week.AddDate(0, 0, (day+6)%7)
			if date.Before(thresholdDate) {
				continue
			}
			if date.Year() > 9999 {
				return time.Time{}, ErrScheduleRange
			}
			wall := time.Date(date.Year(), date.Month(), date.Day(), clock.Hour(), clock.Minute(), 0, 0, time.UTC)
			matches := localOccurrences(wall, location)
			if len(matches) == 0 {
				thresholdWall := time.Date(localThreshold.Year(), localThreshold.Month(), localThreshold.Day(), localThreshold.Hour(), localThreshold.Minute(), localThreshold.Second(), localThreshold.Nanosecond(), time.UTC)
				if !wall.After(thresholdWall) {
					continue
				}
				return time.Time{}, ErrLocalTimeNonexistent
			}
			future := false
			for _, candidate := range matches {
				if candidate.After(threshold) {
					future = true
				}
			}
			if !future {
				continue
			}
			if len(matches) != 1 {
				return time.Time{}, ErrLocalTimeAmbiguous
			}
			if matches[0].Year() < 0 || matches[0].Year() > 9999 {
				return time.Time{}, ErrScheduleRange
			}
			return matches[0].UTC(), nil
		}
		cycle++
	}
	return time.Time{}, ErrScheduleRange
}

// Enumerate offsets around the civil date to detect both sides of a DST fold.
func localOccurrences(wall time.Time, location *time.Location) []time.Time {
	var matches []time.Time
	seen := map[int]bool{}
	end := wall.Add(48 * time.Hour)
	for cursor := wall.Add(-48 * time.Hour); cursor.Before(end); {
		local := cursor.In(location)
		_, offset := local.Zone()
		if !seen[offset] {
			seen[offset] = true
			candidate := wall.Add(-time.Duration(offset) * time.Second)
			actual := candidate.In(location)
			if actual.Year() == wall.Year() && actual.Month() == wall.Month() && actual.Day() == wall.Day() && actual.Hour() == wall.Hour() && actual.Minute() == wall.Minute() {
				matches = append(matches, candidate)
			}
		}
		_, bound := local.ZoneBounds()
		if bound.IsZero() || !bound.After(cursor) {
			break
		}
		cursor = bound
	}
	return matches
}

// EvaluateName renders a naming template with the given counter and raid date.
// Supported variables: {number}, {name}, {date}, {week}.
func EvaluateName(template string, number int, seriesName string, raidDate time.Time) string {
	result := template
	result = strings.ReplaceAll(result, "{number}", strconv.Itoa(number))
	result = strings.ReplaceAll(result, "{name}", seriesName)
	result = strings.ReplaceAll(result, "{date}", raidDate.Format("2006-01-02"))
	_, week := raidDate.ISOWeek()
	result = strings.ReplaceAll(result, "{week}", strconv.Itoa(week))
	return result
}
