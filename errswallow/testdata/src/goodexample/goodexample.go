package goodexample

import "errors"

func load() error { return errors.New("load") }
func save() error { return errors.New("save") }
func run(fn func() error) error {
	return fn()
}
func runVoid(fn func()) {
	fn()
}

func CheckBeforeOverwrite() error {
	var err error
	_ = run(func() error {
		err = load()
		if err != nil {
			return err
		}
		err = save()
		return err
	})
	return err
}

func ReturnFromClosureReadOutside() error {
	var err error
	runVoid(func() {
		err = load()
	})
	return err
}

func ConditionalRead(cond bool) error {
	var err error
	_ = run(func() error {
		err = load()
		if cond && err != nil {
			return err
		}
		err = save()
		return err
	})
	return err
}
