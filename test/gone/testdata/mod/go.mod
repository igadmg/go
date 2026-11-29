module gone.test/demo

go 1.27

require (
	github.com/Mishka-Squat/goecs v0.0.0
	github.com/hymkor/go-lazy v0.0.0
)

replace github.com/Mishka-Squat/goecs => ../runtime/goecs

replace github.com/hymkor/go-lazy => ../runtime/go-lazy
