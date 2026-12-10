package platform

type JumpListTask struct {
	Title     string
	Arguments []string
}

type JumpList struct {
	Tasks  []JumpListTask
	Recent bool
}
