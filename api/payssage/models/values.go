package models

// BasisPoints is a share: 100 are 1%.
type BasisPoints int

func (BasisPoints) Rules() string { return "min=0,max=10000" }
