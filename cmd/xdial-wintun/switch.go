package main

import (
	"errors"
	"time"

	"github.com/kafeifei/xdial/core/windowsdesktop"
)

// The worker uses one private host and a single VPN. Only a manual selection
// that leaves this exact line intact can reuse it. No packet policy is swapped.
var (
	errSwitchExpired     = errors.New("连接状态已变化，未切换场景")
	errSwitchLogin       = errors.New("目标使用另一条 VPN，需断开后手动登录。未更改当前连接。")
	errSwitchUnavailable = errors.New("目标没有可用的安全 VPN 线路。未更改当前连接。")
)

type switchProposal struct {
	revision [32]byte
	from, to string
	since    time.Time
}

// The browser and the final proposal use the same line identity checks.
func switchEligibility(view trayView, current, target lineRow) error {
	if view.phase != trayOnline || !current.usable() {
		return errSwitchExpired
	}
	if !target.usable() {
		return errSwitchUnavailable
	}
	if target.id != current.id || target.server != current.server {
		return errSwitchLogin
	}
	return nil
}

func (c catalog) proposeSwitch(view trayView, id string) (switchProposal, error) {
	sc := c.scene(id)
	if err := switchEligibility(view, c.selected(), c.line(sc.vpnID)); err != nil {
		return switchProposal{}, err
	}
	if id == "" || id != sc.id {
		return switchProposal{}, errSwitchUnavailable
	}
	return switchProposal{c.revision, c.active, id, view.since}, nil
}

// Store.Save still performs its own sealed-file conflict check under lock.
// The only operation available to a confirmed proposal is selection. Normal
// catalog edits keep their disconnected-only gate.
type selectionStore interface {
	Text() (string, error)
	Save(string) error
}

func (p switchProposal) confirm(c catalog, view trayView, store selectionStore, live func() bool) (catalog, error) {
	now, err := c.proposeSwitch(view, p.to)
	if err != nil || now != p || live == nil || !live() {
		return c, errSwitchExpired
	}
	lib, err := store.Text()
	if err != nil {
		return c, errLibrary
	}
	if err = c.checkSnapshot(lib); err != nil {
		return c, err
	}
	next, err := editLibrary(lib, catalogEdit{op: "select", id: p.to})
	if err != nil {
		return c, err
	}
	updated, err := projectLibrary(next)
	if err != nil {
		return c, err
	}
	if updated.active != p.to || updated.automatic || updated.selected() != c.selected() {
		return c, errChanged
	}
	if !live() {
		return c, errSwitchExpired
	}
	if next != lib {
		if err = store.Save(next); err != nil {
			if errors.Is(err, windowsdesktop.ErrConflict) {
				return c, errChanged
			}
			return c, errors.New("未能保存场景，未请求断开")
		}
	}
	return updated, nil
}
