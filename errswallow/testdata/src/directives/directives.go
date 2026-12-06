package directives

import "errors"

func load() error   { return errors.New("load") }
func save() error   { return errors.New("save") }
func run(fn func()) { fn() }

func Suppressed() error {
	var err error
	run(func() {
		//errswallow:ignore intentionally overwrite in fallback
		err = load()
		err = save()
	})
	return err
}

func SuppressedSingleLineClosure() error {
	var err error
	//errswallow:ignore intentionally overwritten by save
	func() { err = load() }()
	err = save()
	return err
}

func UnusedDirective() error {
	var err error
	run(func() {
		//errswallow:ignore not a dead store // want `unused errswallow directive`
		err = load()
	})
	return err
}

func UnusedAtBlockEnd() error {
	var err error
	run(func() {
		err = load()
		//errswallow:ignore no statement follows // want `unused errswallow directive`
	})
	return err
}

func InvalidDirectives() error {
	var err error
	run(func() {
		/*errswallow:ignore block*/ // want `invalid errswallow directive: block comments are not supported; use a line comment`
		err = load()                // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	})
	run(func() {
		//errswallow:unknown reason // want `invalid errswallow directive: unknown directive`
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	})
	run(func() {
		_ = err //errswallow:ignore trailing comment // want `invalid errswallow directive: directive must be on its own line`
	})
	return err
}
