package raidseries

import "time"

// Series defines an explicitly configured local-wall-time raid schedule.
type Series struct {
	ID                int64   `json:"id"`
	CatalogInstanceID *string `json:"catalog_instance_id"`
	RaidSize          *int    `json:"raid_size"`
	Name              string  `json:"name"`
	NameTemplate      string  `json:"name_template"`
	NextRaidNumber    int     `json:"next_raid_number"`
	RaidLeaderID      int64   `json:"raid_leader_id"`
	// LeaderIDs lists all raid leaders in order; the first is RaidLeaderID (ADR 112).
	LeaderIDs     []int64 `json:"leader_ids"`
	Weekdays      []int   `json:"weekdays"`
	IntervalWeeks int64   `json:"interval_weeks"`
	StartTime     string  `json:"start_time"`
	Timezone      string  `json:"timezone"`
	// PlanWeeksAhead keeps this many weeks of future raids created; 0 is off (ADR 078).
	PlanWeeksAhead int `json:"plan_weeks_ahead"`
	// EPPoolID is the EP pool its raids award and spend in; nil means no
	// points (ADR 113). EPAward is the archive award, 0 to 100.
	EPPoolID *int64 `json:"ep_pool_id"`
	EPAward  int    `json:"ep_award"`
	// EndedAt is set when an Admin ended the series; it gets no new raids (ADR 137).
	EndedAt   *time.Time `json:"ended_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}
