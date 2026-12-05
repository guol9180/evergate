//go:build !race

package admin

// raceDetectorEnabled：性能预算用例在 -race 下不作为门禁（SQLite JSON 展开在竞态检测下明显变慢）。
const raceDetectorEnabled = false
