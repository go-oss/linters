package scopes

var savedHook func()

func LexicalScopes(run func(func())) {
	x := 1
	y := 2
	_ = x
	_ = y

	// Same function, different block (must not report).
	if true {
		x = 10
	}
	{
		y = 20
	}

	// Shadowing with := and var inside closure (must not report).
	run(func() {
		x := 100
		x = 101
		_ = x

		var y int
		y, z := 200, 300
		_ = y
		_ = z
	})

	// Closure parameters and named results (must not report).
	_ = func(x int) (y int) {
		x = 1
		y = 2
		_ = x
		return y
	}
}

func ClosureKinds(pair func() (int, error)) func() {
	x := 0

	// Stored in variable.
	fn := func() {
		x = 1 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}
	fn()

	// Stored in package-level variable.
	savedHook = func() {
		x = 2 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}

	// Immediately invoked.
	func() {
		x = 3 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}()

	// Goroutine and defer.
	go func() {
		x = 4 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}()
	defer func() {
		x = 5 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}()

	// Nested closures (must report once per write, from innermost).
	_ = func() {
		mid := 0
		_ = func() {
			x = 6   // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
			mid = 7 // want `write to captured variable "mid" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}
		_ = mid
	}

	// Unreachable code.
	if false {
		_ = func() {
			x = 8 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}
	}

	_ = pair
	_ = x
	// Returned closure.
	return func() {
		x = 9 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}
}
