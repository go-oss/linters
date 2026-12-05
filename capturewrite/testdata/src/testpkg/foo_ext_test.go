package testpkg_test

import "testing"

func TestExternal(t *testing.T) {
	x := 0
	func() {
		x = 1 // want `write to captured variable "x" declared in an enclosing function; use a closure-local variable or document intentional mutation`
	}()
	_ = x
}
