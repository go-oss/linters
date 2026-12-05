package declkinds

type Box struct {
	Val int
}

func (b *Box) MethodReceiver(run func(func())) {
	run(func() {
		b = &Box{Val: 1} // want `write to captured variable "b" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	})
}

func ParamsAndNamedReturn(arg int, run func(func())) (ret int) {
	run(func() {
		arg = 10 // want `write to captured variable "arg" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		ret = 20 // want `write to captured variable "ret" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	})
	return ret
}

func LoopVars(items []string, run func(func())) {
	for i := 0; i < 3; i++ {
		run(func() {
			i = 99 // want `write to captured variable "i" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		})
	}
	for k, v := range items {
		run(func() {
			k = 1   // want `write to captured variable "k" declared in an enclosing function; use a closure-local variable or document intentional mutation`
			v = "x" // want `write to captured variable "v" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		})
		_ = k
		_ = v
	}
}

func TypeSwitchImplicitVar(x any, run func(func())) {
	switch v := x.(type) {
	case int:
		run(func() {
			v = 42 // want `write to captured variable "v" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		})
		_ = v
	}
}
