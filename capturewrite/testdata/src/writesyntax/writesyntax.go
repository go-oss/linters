package writesyntax

func WriteForms(ch <-chan int, items []int, m map[string]int, run func(func())) {
	var a, b, c int
	var s string
	local := 0
	_ = local

	run(func() {
		a = 1                     // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		b, c = 2, 3               // want `write to captured variable "b" declared in an enclosing function; use a closure-local variable or document intentional mutation` `write to captured variable "c" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		a += 5                    // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		a++                       // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		b--                       // want `write to captured variable "b" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		(c) = 4                   // want `write to captured variable "c" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		(a)++                     // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		items = append(items, 10) // want `write to captured variable "items" declared in an enclosing function; use a closure-local variable or document intentional mutation`

		for s, a = range m { // want `write to captured variable "s" declared in an enclosing function; use a closure-local variable or document intentional mutation` `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
			_ = s
			_ = a
		}

		select {
		case a = <-ch: // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		default:
		}

		if b = 10; b > 0 { // want `write to captured variable "b" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}

		switch c = 20; c { // want `write to captured variable "c" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}

		// Mixed outer and closure-local/blank on LHS
		inner := 0
		a, inner, _ = 1, 2, 3 // want `write to captured variable "a" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		_ = inner
	})
}
