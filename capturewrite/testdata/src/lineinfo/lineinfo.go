package lineinfo

func Line(run func(func())) {
	x := 0
	run(func() {
//line other.go:100
		//capturewrite:ignore reason
		x = 1
	})
	_ = x
}

func Remapped(run func(func())) {
	x := 0
//line remap.go:2
	run(func() {
		x = 1 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	})
	_ = x
}
