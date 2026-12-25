package a

type item struct {
	Name *string
	N    *int
}

func get() int           { return 1 }
func pair() (int, error) { return 1, nil }
func take(p *int)        {}
func read(p *int) int    { return *p }

func flagged(in item, name string) []item {
	email := "a@b.c" // want `email is only used as &email: write email := new\("a@b.c"\) and use email, or write new\("a@b.c"\) in place of &email$`
	n := get()       // want `n is only used as &n`
	x, y := 1, 2     // want `x is only used as &x` `y is only used as &y`
	name2 := name    // want `name2 is only used as &name2`
	take(&x)
	take((&(y)))
	return []item{{Name: &email, N: &n}, {Name: &name2}}
}

func shadow(name string) *string {
	{
		name := name // want `name is only used as &name`
		return &name
	}
}

func loopAndClosure() func() *int {
	a := 1 // want `a is only used as &a: write a := new\(1\) and use a$`
	for range 3 {
		take(&a)
	}
	b := 2 // want `b is only used as &b: write b := new\(2\) and use b$`
	return func() *int { return &b }
}

func inIf() {
	if v := get(); read(&v) > 0 { // want `v is only used as &v`
		return
	}
}

func twice() {
	read1 := 1 // want `read1 is only used as &read1: write read1 := new\(1\) and use read1$`
	take(&read1)
	take(&read1)
}

func fine(s []int) *int {
	readLater := 2
	take(&readLater)
	_ = readLater

	reassigned := 3
	reassigned = 4
	take(&reassigned)

	lit := item{}
	_ = &lit

	arr := s
	take(&arr[0])

	st := in()
	take(&st.v)

	var zero int
	take(&zero)

	v, err := pair()
	_ = err
	return &v
}

type box struct{ v int }

func in() box { return box{} }
