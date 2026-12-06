package outofscope

import "errors"

func load() error   { return errors.New("load") }
func save() error   { return errors.New("save") }
func usePtr(*error) {}
func run(fn func()) { fn() }
func loadVal() int  { return 1 }
func saveVal() int  { return 2 }

// Non-captured local variable (ineffassign territory).
func NonCapturedLocal() error {
	var err error
	err = load()
	err = save()
	return err
}

// Callback (b2) with outer overwrite is out of scope.
func CallbackOuterOverwrite() error {
	var err error
	run(func() {
		err = load()
	})
	err = save()
	return err
}

// Address-taken variable bails out.
func AddressTaken() error {
	var err error
	usePtr(&err)
	run(func() {
		err = load()
		err = save()
	})
	return err
}

// Address-taken inside closure bails out.
func AddressTakenInClosure() error {
	var err error
	run(func() {
		usePtr(&err)
		err = load()
		err = save()
	})
	return err
}

// Non-error captured variable is out of scope.
func NonErrorCaptured() int {
	var x int
	run(func() {
		x = loadVal()
		x = saveVal()
	})
	return x
}

// Go statement closure outer composition is out of scope.
func GoClosureOuter() error {
	var err error
	go func() {
		err = load()
	}()
	err = save()
	return err
}

// Defer closure outer composition is out of scope.
func DeferClosureOuter() error {
	var err error
	defer func() {
		err = load()
	}()
	err = save()
	return err
}
