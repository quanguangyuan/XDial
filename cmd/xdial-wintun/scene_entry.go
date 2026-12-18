package main

import "errors"

// The standard client switches scenes only while disconnected. The online
// comparison belongs to the legacy single-target mode, which pins a /32.
var errSceneConnected = errors.New("已连接时不能切换场景。请先断开，再选择场景。")

type sceneAction uint8

const (
	sceneChoose sceneAction = iota
	sceneDisconnectFirst
	sceneOnlineCompare
	sceneRulesPolicy
	sceneLocked
)

// sceneEntryAction is shared by the tray menu, F2 and the home panel so all
// three entries behave the same for one tray state.
func sceneEntryAction(home bool, v trayView, rules bool) sceneAction {
	switch {
	case v.canStart():
		return sceneChoose
	case home:
		return sceneDisconnectFirst
	case v.phase == trayOnline && rules:
		return sceneRulesPolicy
	case v.phase == trayOnline:
		return sceneOnlineCompare
	default:
		return sceneLocked
	}
}

func sceneMenuLabel(home bool, v trayView, rules bool) string {
	switch sceneEntryAction(home, v, rules) {
	case sceneRulesPolicy:
		return "当前网段策略…　F2"
	case sceneOnlineCompare:
		return "比较与切换场景…　F2"
	}
	return "选择场景…　F2"
}
