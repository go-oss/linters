package badexample

import "errors"

func load() error { return errors.New("load") }
func save() error { return errors.New("save") }
func run(fn func() error) error {
	return fn()
}

func OverwriteInClosure() error {
	var err error
	_ = run(func() error {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
		return err
	})
	return err
}

func OverwriteImmediateClosureAndOuter() error {
	var err error
	func() {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
	}()
	err = save()
	return err
}

func OverwriteInOuterBlockWithCapture(cond bool) (err error) {
	defer func() {
		if err != nil {
			_ = err
		}
	}()
	if cond {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	}
	return err
}
