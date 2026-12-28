package files

import "github.com/TrieOH/ts/kit/jobs"

func (o *Operations) Jobs() jobs.List {
	return jobs.List{jobs.Daily("files.cleanup", o.DeleteUnused)}
}
