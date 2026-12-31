package helper

type TrayHelper interface {
	AutoElevateSelf() error
	IsAdmin() bool
	ShowMsgBox(msg string, btnType uint) int
}
