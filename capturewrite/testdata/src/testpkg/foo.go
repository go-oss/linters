package testpkg

func ProductionFunc(run func(func())) {
	x := 0
	run(func() {
		x = 1 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	})
	_ = x
}
