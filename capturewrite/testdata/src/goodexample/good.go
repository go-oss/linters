package goodexample

type Record struct{}

func ProcessGood(
	load func() (*Record, error),
	remove func(*Record) error,
	run func(func() error) error,
) error {
	return run(func() error {
		record, err := load()
		if err != nil {
			return err
		}
		if err := remove(record); err != nil {
			return err
		}
		return nil
	})
}
