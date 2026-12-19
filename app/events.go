package app

// 原生事件桥：桌面版把服务端状态变化通过 Wails v3 事件推给前端，
// 前端用 @wailsio/runtime 的 Events.On 监听，不再依赖 SSE 或定时轮询。
//
// 事件列表：
//   - xpilot:event       选点阶段/完成事件，data = {type, text}
//   - xpilot:access-log  访问日志有新增（合并通知，前端收到后拉取快照）
//   - xpilot:report      新的选点报告已保存，data = {id}

import "sync"

var (
	eventSinkMu sync.RWMutex
	eventSink   func(name string, data interface{})
)

// SetEventSink 注入事件发送函数；桌面版在创建 Wails 应用后注入，
// 测试或无 GUI 环境下保持为 nil，emitEvent 会静默忽略。
func SetEventSink(fn func(name string, data interface{})) {
	eventSinkMu.Lock()
	eventSink = fn
	eventSinkMu.Unlock()
}

func emitEvent(name string, data interface{}) {
	eventSinkMu.RLock()
	sink := eventSink
	eventSinkMu.RUnlock()
	if sink != nil {
		sink(name, data)
	}
}

func hasEventSink() bool {
	eventSinkMu.RLock()
	defer eventSinkMu.RUnlock()
	return eventSink != nil
}
