package models

// Position is where a step or a field comes, from 1.
type Position int

func (Position) Rules() string { return "min=1" }
