//go:build !race

package imaging_test

// raceEnabled is true when the tests run with -race, which inflates the heap and
// makes TestMakeVariantsPeakMemory's numbers meaningless.
const raceEnabled = false
