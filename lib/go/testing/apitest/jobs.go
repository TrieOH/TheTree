package apitest

import (
	"net/url"

	"github.com/TrieOH/ts/kit/jobs"
)

// RunJob runs a job, with what it takes if anything, and checks that it worked.
// For one that has to fail, see Jobs.Run.
func (s *Suite) RunJob(name string, arg ...any) {
	s.Helper()
	var takes any
	if len(arg) > 0 {
		takes = arg[0]
	}
	got := s.Jobs.Run(s, name, takes)
	if got != jobs.Done {
		s.Fatalf("%s: %s", name, got)
	}
}

// TokenSentTo is the token in the link of the last email to an address. It does
// the jobs that wait first, which are what sends the emails.
func (s *Suite) TokenSentTo(address string) string {
	s.Helper()
	s.Jobs.Work(s)
	emails := s.Mail.To(s, address)
	if len(emails) == 0 {
		s.Fatalf("%s got no email", address)
	}
	last := emails[len(emails)-1]
	for _, link := range last.Links() {
		u, err := url.Parse(link)
		if err == nil && u.Query().Has("token") {
			return u.Query().Get("token")
		}
	}
	s.Fatalf("no link with a token in %q: %s", last.Subject, last.Text)
	return ""
}
