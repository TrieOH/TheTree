package reports

import "time"

// RetentionYears is how long a report is kept, handled or not. It's long
// enough to see a pattern in what is reported about a project, and short for
// what strangers wrote about others. The reporter's email goes with it.
const RetentionYears = 2

// RetentionCutoff is when the reports to delete were made, or before.
func RetentionCutoff(now time.Time) time.Time { return now.AddDate(-RetentionYears, 0, 0) }
