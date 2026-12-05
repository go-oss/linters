package missingreason

func MissingReason(run func(func())) {
	other := 0
	run(func() {
		//capturewrite:ignore
		other = 1

		//capturewrite:ignore
		other = 2
	})
	_ = other
}
