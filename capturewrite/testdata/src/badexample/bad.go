package badexample

type Record struct{}

func ProcessBad(
	record *Record,
	load func() (*Record, error),
	remove func(*Record) error,
	run func(func() error) error,
) (err error) {
	err = run(func() error {
		record, err = load()                  // want `write to captured variable "record" declared in an enclosing function; use a closure-local variable or document intentional mutation` `write to captured variable "err" declared in an enclosing function; use a closure-local variable or document intentional mutation`
		if err = remove(record); err != nil { // want `write to captured variable "err" declared in an enclosing function; use a closure-local variable or document intentional mutation`
			return err
		}
		return nil
	})
	return err
}
