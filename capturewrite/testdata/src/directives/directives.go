package directives

func Collect(build func() int, pair func() (int, error), save func() error, items []int, run func(func() error) error) (int, error) {
	var result int
	var other int
	var err error
	var fn func()

	err = run(func() error {
		//capturewrite:ignore return computed result to caller
		result = build()

		//capturewrite:ignore suppress both LHS targets
		result, err = pair()

		//capturewrite:ignore suppress only if-init write
		if err = save(); err != nil {
			return err
		}

		//capturewrite:ignore suppress range assign only, not body
		for result = range items {
			other = 1 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}

		// Does not propagate to RHS closure or subsequent statement.
		//capturewrite:ignore intentional assignment of callback
		fn = func() {
			other = 2 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}
		other = 3 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		_ = fn

		// Blank line between directive and statement: unused + still reported.
		//capturewrite:ignore blank line breaks association // want "unused capturewrite directive"

		other = 4 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`

		// Another comment between directive and statement: unused + still reported.
		//capturewrite:ignore intermediate comment breaks association // want "unused capturewrite directive"
		// regular explanation comment
		other = 5 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`

		// Inline trailing comment is invalid.
		other = 6 //capturewrite:ignore trailing comment // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation` "invalid capturewrite directive: directive must be on its own line"

		// Block comment is invalid.
		/*capturewrite:ignore block comment*/ // want "invalid capturewrite directive: block comments are not supported; use a line comment"
		other = 7                             // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`

		// Unknown directive.
		//capturewrite:allow reason // want "invalid capturewrite directive: unknown directive"
		//capturewrite:ignorefoo reason // want "invalid capturewrite directive: unknown directive"

		// Unused directive on local declaration / local write.
		//capturewrite:ignore not needed here // want "unused capturewrite directive"
		local := 1
		local = 2
		_ = local

		// Ambiguous: for-init and for-post on the same start line.
		//capturewrite:ignore ambiguous for header // want "invalid capturewrite directive: ambiguous directive; multiple statements start on the next line, split them onto separate lines"
		for other = 0; other < 1; other++ { // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation` `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		}

		// nolint is not recognized as suppression in standalone mode.
		//nolint:capturewrite
		other = 10 // want `write to captured variable "other" declared in an enclosing function; use a closure-local variable or document intentional mutation`

		// Regular comment with capturewrite: (space after //) is not a directive.
		// capturewrite: this is a normal comment

		return nil
	})
	_ = other
	return result, err
}
