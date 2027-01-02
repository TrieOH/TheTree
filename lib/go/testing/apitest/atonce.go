package apitest

import (
	"sync"

	"github.com/TrieOH/ts/kit/testclient"
)

// AtOnce does each thing that many times, all at the same moment, and gives the
// problems of what was refused. i tells the times apart, from 0.
//
//	refused := s.AtOnce(12, func(int) *testclient.Problem {
//		_, problem := s.Nobody().AnswerForm(form.ID, body)
//		return problem
//	})
//	s.Equal(len(refused), 9)
func (s *Suite) AtOnce(times int, do ...func(i int) *testclient.Problem) []*testclient.Problem {
	s.Helper()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var refused []*testclient.Problem
	start := make(chan struct{})
	for _, one := range do {
		for i := range times {
			wg.Go(func() {
				<-start
				problem := one(i)
				if problem != nil {
					mu.Lock()
					defer mu.Unlock()
					refused = append(refused, problem)
				}
			})
		}
	}
	close(start)
	wg.Wait()
	// A check that fails in there only stops its own goroutine.
	if s.Failed() {
		s.FailNow()
	}
	return refused
}
