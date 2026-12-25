package legal_documents

import "time"

// How long the acceptances of a deleted account are kept, from its deletion.
// Ten years is the general limitation period of the Brazilian Civil Code
// (art. 205); the IP and user agent are only useful for the shorter one of
// consumer claims (CDC art. 27).
const (
	RecordYears     = 10
	ClientInfoYears = 5
)

// RetentionCutoffs are the deletion times before which an account's records
// lose their IP and user agent, and are deleted.
func RetentionCutoffs(now time.Time) (clientInfoBefore, recordBefore time.Time) {
	return now.AddDate(-ClientInfoYears, 0, 0), now.AddDate(-RecordYears, 0, 0)
}
