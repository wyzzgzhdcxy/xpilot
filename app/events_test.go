package app

import (
	"sync"
	"testing"
)

func TestPushEventUsesWailsEventSink(t *testing.T) {
	var mu sync.Mutex
	var gotName string
	var gotData interface{}
	SetEventSink(func(name string, data interface{}) {
		mu.Lock()
		gotName, gotData = name, data
		mu.Unlock()
	})
	defer SetEventSink(nil)

	s := &Service{hub: pushHub{subs: map[chan string]struct{}{}}}
	s.pushEvent("stage", "拉取订阅中")

	mu.Lock()
	name, data := gotName, gotData
	mu.Unlock()
	if name != "xpilot:event" {
		t.Fatalf("事件名 = %q，期望 xpilot:event", name)
	}
	m, ok := data.(map[string]string)
	if !ok || m["type"] != "stage" || m["text"] != "拉取订阅中" {
		t.Fatalf("事件数据不符: %#v", data)
	}
}
