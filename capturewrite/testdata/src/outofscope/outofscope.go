package outofscope

import "otherpkg"

var pkgVar int

type User struct {
	Name string
}

func OutOfScope(run func(func())) {
	user := User{Name: "a"}
	items := []int{1, 2, 3}
	ptr := new(int)
	readOnly := 42

	run(func() {
		_ = readOnly
		pkgVar = 10
		otherpkg.Exported = 20
		user.Name = "b"
		items[0] = 99
		*ptr = 100
		mutate(&user)
	})
}

func mutate(u *User) {
	u.Name = "c"
}
