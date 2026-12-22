package moderation

import "time"

// RetentionYears is how long a lifted ban and a warning are kept, as long as
// their entries in the audit log.
const RetentionYears = 5

// RetentionCutoff is when the bans to delete were lifted, or before.
func RetentionCutoff(now time.Time) time.Time { return now.AddDate(-RetentionYears, 0, 0) }
