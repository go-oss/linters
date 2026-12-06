package missingreason

import "errors"

func load() error   { return errors.New("load") }
func save() error   { return errors.New("save") }
func run(fn func()) { fn() }

func MissingReason() error {
	var err error
	run(func() {
		//errswallow:ignore
		err = load()
		err = save()
	})
	run(func() {
		//errswallow:ignore
		err = load()
		err = save()
	})
	return err
}
