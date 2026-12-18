package windowsdesktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/kafeifei/xdial/core/controlpipe"
)

// OpError is a stable code from the service or this controller.
type OpError struct {
	Code string
	Err  error
}

func (e *OpError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Code + ": " + e.Err.Error()
	}
	return e.Code
}

func (e *OpError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Explain returns a short description for a known code. The code itself stays
// visible; this text does not replace it or claim traffic is captured.
func Explain(code string) string {
	switch code {
	case "", "ok":
		return ""
	case "ingress_unavailable":
		return "系统入口尚未安装，流量没有被接管。这不是连接成功。"
	case "waiting_network":
		return "等待可用网络，连接意图已保留"
	case "maintenance_required":
		return "安装维护未完成，请先恢复或完成升级"
	case "cleanup_required":
		return "上次系统入口未能完整撤销，请先断开并清理后再连接"
	case "ingress_install_failed":
		return "系统入口启用失败，请检查服务状态"
	case "switch_failed":
		return "场景切换失败，请核对当前连接状态"
	case "cancelled":
		return "操作已取消"
	case "revision_conflict":
		return "服务状态已变化，请再试一次"
	case "invalid_profile_or_missing_cache":
		return "配置无效，或缺少已验证的离线规则缓存"
	case "invalid_state":
		return "服务不在可接受这个操作的状态"
	case "profile_exceeds_control_limit":
		return "配置超过控制接口大小限制"
	case "profile_contains_local_path":
		return "配置里含有本机文件路径或进程号，不能交给服务"
	case "configuration_busy":
		return "配置库正被其他程序占用，原文件未改动，请稍后再试"
	case "service_unavailable":
		return "服务未运行，或管道与服务账号不匹配"
	case "configuration_unreadable":
		return "配置库无法读取，原文件未改动"
	case "configuration_conflict":
		return "配置库已被其他版本更新，请重新打开"
	case "no_scenario":
		return "还没有可连接的场景"
	case "invalid_profile":
		return "配置无法导入或保存"
	case "network_observer_failed":
		return "系统网络事实无法读取，已停止沿用旧快照"
	default:
		return "操作未完成"
	}
}

// Status is the service snapshot the desktop is allowed to see.
type Status struct {
	Instance              string          `json:"instance"`
	Revision              uint64          `json:"revision"`
	Connection            json.RawMessage `json:"connection"`
	Ingress               string          `json:"ingress"`
	IngressScope          string          `json:"ingressScope"`
	NetworkObserverFailed bool            `json:"networkObserverFailed"`
	CleanupRequired       bool            `json:"cleanupRequired"`
}

// Service talks to the installed Windows service. It does not start one.
type Service interface {
	Status(ctx context.Context) (Status, error)
	Call(ctx context.Context, operation string, status Status, profile string) (string, Status, error)
}

// View is the desktop snapshot. It does not invent traffic rates or an egress.
type View struct {
	Instance              string
	Revision              uint64
	ServiceUp             bool
	Phase                 string
	Desired               bool
	Scenarios             []Scenario
	Code                  string
	Ingress               string
	IngressScope          string
	NetworkObserverFailed bool
	CleanupRequired       bool
}

func (v View) StatusText() string {
	if v.ServiceUp && v.CleanupRequired {
		return "待清理"
	}
	switch v.Phase {
	case "unavailable":
		return "服务未运行"
	case "disconnected":
		return "未连接"
	case "connecting":
		return "正在连接"
	case "connected":
		if !v.ServiceUp || v.Ingress == "unavailable" || v.Code == "ingress_unavailable" || v.IngressScope == "wfp-absent" || v.IngressScope == "none" {
			return "未确认连接"
		}
		return "已连接"
	case "waiting_network":
		return "等待网络"
	case "backoff":
		return "正在重试"
	case "failed":
		return "连接失败"
	default:
		if v.Phase == "" {
			return "未知状态"
		}
		return v.Phase
	}
}

func (v View) IngressText() string {
	if v.Code == "ingress_unavailable" || v.Ingress == "unavailable" || v.IngressScope == "wfp-absent" || v.IngressScope == "none" {
		return Explain("ingress_unavailable")
	}
	if v.Ingress == "ready" && v.IngressScope == "wfp" {
		return "系统入口已由服务报告为就绪"
	}
	if v.Ingress == "" {
		return ""
	}
	return "系统入口：" + v.Ingress
}

func (v View) CanConnect() bool {
	return v.ServiceUp && !v.Desired && !v.CleanupRequired && !v.NetworkObserverFailed &&
		v.Ingress == "ready" && v.IngressScope != "wfp-absent" && v.IngressScope != "none"
}

func (v View) CanDisconnect() bool {
	return v.ServiceUp && (v.Desired || v.CleanupRequired)
}

func (v View) ActionText() string {
	if v.CleanupRequired {
		if v.Desired {
			return "断开并清理"
		}
		return "重试清理"
	}
	if v.Desired {
		if v.Phase == "connected" {
			return "断开"
		}
		return "取消"
	}
	return "连接"
}

// Controller binds the user library to the installed service.
type Controller struct {
	store   *Store
	service Service
}

func New(store *Store, service Service) *Controller {
	return &Controller{store: store, service: service}
}

func (c *Controller) Snapshot(ctx context.Context) View {
	view := View{Phase: "unavailable", Code: "service_unavailable"}
	if c == nil || c.store == nil {
		view.Code = "configuration_unreadable"
		return view
	}
	if err := c.store.Reload(); err != nil {
		view.Code = "configuration_unreadable"
		return view
	}
	scenes, err := c.store.Scenarios()
	if err != nil {
		view.Code = "configuration_unreadable"
		return view
	}
	view.Scenarios = scenes
	if c.service == nil {
		return view
	}
	status, err := c.service.Status(ctx)
	if err != nil {
		view.Code = "service_unavailable"
		return view
	}
	return viewFrom(status, scenes, "")
}

func (c *Controller) Connect(ctx context.Context) (View, error) {
	if c == nil || c.store == nil {
		return c.fail(ErrUnreadable)
	}
	if err := c.store.Reload(); err != nil {
		return c.fail(err)
	}
	runtime, err := c.store.Runtime()
	if err != nil {
		return c.fail(err)
	}
	scenes, err := scenariosFromRuntime(runtime)
	if err != nil {
		return c.fail(err)
	}
	active := false
	for _, scene := range scenes {
		if scene.Active {
			active = true
			break
		}
	}
	if !active {
		return c.fail(ErrNoScenario)
	}
	return c.mutate(ctx, "connect", runtime)
}

func (c *Controller) Disconnect(ctx context.Context) (View, error) {
	return c.mutate(ctx, "disconnect", "")
}

// DisconnectFromView binds a click to the session shown when the user chose
// the action. Never replay cleanup against a newer connection on conflict.
func (c *Controller) DisconnectFromView(ctx context.Context, observed View) (View, error) {
	if !observed.CanDisconnect() {
		return observed, &OpError{Code: "invalid_state"}
	}
	expected := Status{Instance: observed.Instance, Revision: observed.Revision}
	code, next, err := c.service.Call(ctx, "disconnect", expected, "")
	if err != nil {
		return c.fail(err)
	}
	view := viewFrom(next, observed.Scenarios, code)
	if code != "ok" {
		return view, &OpError{Code: code}
	}
	return view, nil
}

// SelectScenario saves a disconnected choice locally. A desired connection
// submits the new profile to the service; the old connection stays up until
// that service transaction commits.
func (c *Controller) SelectScenario(ctx context.Context, id string) (View, error) {
	return c.SelectFromView(ctx, id, c.Snapshot(ctx))
}

func (c *Controller) SelectFromView(ctx context.Context, id string, observed View) (View, error) {
	current := c.Snapshot(ctx)
	if current.ServiceUp != observed.ServiceUp || current.Desired != observed.Desired || current.Instance != observed.Instance || current.Revision != observed.Revision {
		return current, &OpError{Code: "revision_conflict"}
	}
	if !current.ServiceUp && current.Code != "service_unavailable" {
		return current, &OpError{Code: current.Code}
	}
	if current.CleanupRequired {
		return current, &OpError{Code: "cleanup_required"}
	}
	next, runtime, err := c.store.PreviewScenario(id)
	if err != nil {
		return current, operationError(err)
	}
	if !current.ServiceUp || !current.Desired {
		if err = c.store.Save(next); err != nil {
			return current, operationError(err)
		}
		return c.Snapshot(ctx), nil
	}
	code, status, err := c.service.Call(ctx, "switch", Status{Instance: current.Instance, Revision: current.Revision}, runtime)
	if err != nil {
		return c.fail(err)
	}
	if code != "ok" {
		return viewFrom(status, current.Scenarios, code), &OpError{Code: code}
	}
	if err = c.store.Save(next); err != nil {
		return viewFrom(status, current.Scenarios, ""), operationError(err)
	}
	return c.Snapshot(ctx), nil
}

func (c *Controller) Import(ctx context.Context, raw, name string) (View, error) {
	if strings.Contains(raw, "\x00") || strings.Contains(name, "\x00") {
		return c.fail(ErrUnreadable)
	}
	if err := c.store.ImportProfile(raw, name); err != nil {
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrUnreadable) || errors.Is(err, ErrAbsent) || errors.Is(err, ErrBusy) {
			return c.fail(err)
		}
		view := c.Snapshot(ctx)
		view.Code = "invalid_profile"
		return view, &OpError{Code: "invalid_profile", Err: err}
	}
	return c.Snapshot(ctx), nil
}

func (c *Controller) mutate(ctx context.Context, operation, profile string) (View, error) {
	var last View
	for attempt := 0; attempt < 2; attempt++ {
		status, err := c.service.Status(ctx)
		if err != nil {
			return c.fail(err)
		}
		code, next, err := c.service.Call(ctx, operation, status, profile)
		if err != nil {
			return c.fail(err)
		}
		scenes, _ := c.store.Scenarios()
		last = viewFrom(next, scenes, code)
		if code == "revision_conflict" && attempt == 0 {
			continue
		}
		if code != "ok" && code != "waiting_network" {
			return last, &OpError{Code: code}
		}
		return last, nil
	}
	return last, &OpError{Code: last.Code}
}

func (c *Controller) fail(err error) (View, error) {
	view := View{Phase: "unavailable"}
	if c != nil && c.store != nil {
		if scenes, sceneErr := c.store.Scenarios(); sceneErr == nil {
			view.Scenarios = scenes
			view.Phase = "disconnected"
		}
	}
	op := operationError(err)
	view.Code = op.Code
	if op.Code == "service_unavailable" {
		view.Phase = "unavailable"
	}
	return view, op
}

func operationError(err error) *OpError {
	var op *OpError
	if errors.As(err, &op) {
		return op
	}
	code := "service_unavailable"
	switch {
	case errors.Is(err, ErrConflict):
		code = "configuration_conflict"
	case errors.Is(err, ErrNoScenario):
		code = "no_scenario"
	case errors.Is(err, ErrBusy):
		code = "configuration_busy"
	case errors.Is(err, ErrAbsent), errors.Is(err, ErrUnreadable):
		code = "configuration_unreadable"
	}
	return &OpError{Code: code, Err: err}
}

func viewFrom(status Status, scenes []Scenario, code string) View {
	var state struct {
		Desired bool   `json:"desired"`
		Phase   string `json:"phase"`
	}
	if len(status.Connection) != 0 {
		_ = json.Unmarshal(status.Connection, &state)
	}
	phase := state.Phase
	if phase == "" {
		phase = "disconnected"
	}
	if code == "" {
		switch {
		case status.CleanupRequired:
			code = "cleanup_required"
		case status.NetworkObserverFailed:
			code = "network_observer_failed"
		case status.Ingress == "unavailable":
			code = "ingress_unavailable"
		}
	}
	return View{
		Instance: status.Instance, Revision: status.Revision,
		ServiceUp:             true,
		Phase:                 phase,
		Desired:               state.Desired,
		Scenarios:             scenes,
		Code:                  code,
		Ingress:               status.Ingress,
		IngressScope:          status.IngressScope,
		NetworkObserverFailed: status.NetworkObserverFailed,
		CleanupRequired:       status.CleanupRequired,
	}
}

// controlProfileCode checks a runtime profile before it crosses the control
// pipe. It returns "" when the profile may be sent, otherwise the code the
// window shows. Local file paths and process IDs never travel to the service;
// the check looks at decoded JSON keys and string values, so escape sequences
// such as "a:\\n" inside ordinary strings are not mistaken for paths.
func controlProfileCode(profile string) string {
	if profileTooLarge(profile) {
		return "profile_exceeds_control_limit"
	}
	decoder := json.NewDecoder(strings.NewReader(profile))
	decoder.UseNumber()
	var root any
	if decoder.Decode(&root) != nil || decoder.More() {
		return "invalid_profile"
	}
	if carriesLocalPath(root) {
		return "profile_contains_local_path"
	}
	return ""
}

func carriesLocalPath(value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if strings.EqualFold(key, "pid") || containsLocalPath(key) || carriesLocalPath(child) {
				return true
			}
		}
	case []any:
		for _, child := range v {
			if carriesLocalPath(child) {
				return true
			}
		}
	case string:
		return containsLocalPath(v)
	}
	return false
}

// containsLocalPath looks anywhere in a decoded key or string for a local
// filesystem reference: a file: URL, a drive path (C:\x, or C:/x when the
// drive letter starts a word, so https://host is not one), or a UNC/device
// prefix (\\). Decoded text only holds a backslash when the JSON escaped one,
// so escapes such as "a:\n" do not match.
func containsLocalPath(s string) bool {
	if strings.Contains(strings.ToLower(s), "file:") || strings.Contains(s, `\\`) {
		return true
	}
	for i := 1; i+1 < len(s); i++ {
		if s[i] != ':' || !isASCIILetter(s[i-1]) {
			continue
		}
		if s[i+1] == '\\' {
			return true
		}
		if s[i+1] == '/' && (i == 1 || !isASCIIAlnum(s[i-2])) {
			return true
		}
	}
	return false
}

func isASCIILetter(c byte) bool {
	c |= 0x20
	return c >= 'a' && c <= 'z'
}

func isASCIIAlnum(c byte) bool { return isASCIILetter(c) || (c >= '0' && c <= '9') }

func profileTooLarge(profile string) bool {
	return profile == "" || len(profile) >= controlpipe.MaxFrame
}

// CallBudget is the desktop's bound for one service mutation.
func CallBudget() time.Duration { return 15 * time.Second }
