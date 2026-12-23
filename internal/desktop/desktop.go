// Package desktop 封装桌面平台单实例、托盘、错误提示与文件定位。
package desktop

// TrayActions 是托盘触发的应用动作：左键 / 键盘选择执行 OpenAdmin，右键菜单按项分发。
type TrayActions struct {
	OpenAdmin  func()
	OpenData   func()
	OpenConfig func()
	Restart    func()
	Exit       func()
}
