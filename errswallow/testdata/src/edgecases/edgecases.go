package edgecases

import (
	"errors"
	"fmt"
)

type customErr struct{ msg string }

func (e *customErr) Error() string { return e.msg }

type errAlias = error

func load() error            { return errors.New("load") }
func save() error            { return errors.New("save") }
func loadCustom() *customErr { return &customErr{"load"} }
func saveCustom() *customErr { return &customErr{"save"} }
func run(fn func())          { fn() }

func LoopImmediateOverwrite(items []int) error {
	var err error
	for range items {
		func() {
			err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		}()
	}
	err = save()
	return err
}

func LoopImmediateReadAtReturn(items []int) error {
	var err error
	for range items {
		func() {
			err = load()
		}()
	}
	return err
}

func NamedReturnWithDeferRead() (err error) {
	defer func() {
		if err != nil {
			_ = err
		}
	}()
	func() {
		err = load()
	}()
	return
}

func NamedReturnWithDeferOverwrite() (err error) {
	defer func() {
		if err != nil {
			_ = err
		}
	}()
	func() {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
	}()
	err = save()
	return
}

func NestedClosures() error {
	var err error
	func() {
		run(func() {
			err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
			err = save()
		})
	}()
	return err
}

func NestedImmediateClosures() error {
	var err error
	func() {
		func() {
			err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		}()
		err = save()
	}()
	return err
}

func CustomErrorType() *customErr {
	var err *customErr
	run(func() {
		err = loadCustom() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = saveCustom()
	})
	return err
}

func TypeAliasError() errAlias {
	var err errAlias
	run(func() {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	})
	return err
}

func WrapSelfDoesRead() error {
	var err error
	run(func() {
		err = load()
		err = fmt.Errorf("wrap: %w", err)
	})
	return err
}

func DeferInternalOverwrite() error {
	var err error
	defer func() {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	}()
	return err
}

func GoInternalOverwrite() error {
	var err error
	go func() {
		err = load() // want `value assigned to captured error variable "err" is overwritten before being read`
		err = save()
	}()
	return err
}

func CallbackReadBetweenStores() error {
	var err error
	func() {
		err = load()
	}()
	run(func() {
		_ = err
	})
	err = save()
	return err
}
