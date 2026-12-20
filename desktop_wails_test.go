package main

import "testing"

// TestWantsStartMinimized 覆盖 -s 参数识别：
// 既要认出夹在其它参数中间的 -s，也不能把 -silent / --s 之类误判成静默启动，
// 否则第二次启动时本该唤醒窗口，却把已有窗口状态原样保留下来。
func TestWantsStartMinimized(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{"无参数", []string{}, false},
		{"仅 -s", []string{"-s"}, true},
		{"带 exe 路径", []string{`C:\tools\xpilot.exe`, "-s"}, true},
		{"夹在其它参数中间", []string{"--foo", "-s", "bar"}, true},
		{"多个参数含 -s", []string{"-s", "--foo", "bar"}, true},
		{"相似长参数", []string{"-silent"}, false},
		{"双横线", []string{"--s"}, false},
		{"带等号", []string{"-s=true"}, false},
		{"普通单词", []string{"s"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsStartMinimized(tc.args); got != tc.want {
				t.Errorf("wantsStartMinimized(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
