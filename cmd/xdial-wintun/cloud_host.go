package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/kafeifei/xdial/core/cloudhost"
	"github.com/kafeifei/xdial/core/config"
)

// 我的云主机 follows the Mac flow in apple/CloudHost: confirm the host key
// before any credential is sent, inspect read-only, review the exact changes,
// deploy with rollback, test HTTPS through the new proxy and only then save
// an ordinary Shadowsocks line. SSH credentials live only in this flow's
// memory. They are never logged or written to the library or the account store.

type cloudHostSession interface {
	Inspect(context.Context) (cloudhost.Report, error)
	Plan(int) (cloudhost.Plan, error)
	Deploy(context.Context, int, func(cloudhost.Event)) (cloudhost.Result, error)
	Close() error
}

// cloudHostMeasurement mirrors the libbox throughput probe result.
type cloudHostMeasurement struct {
	LatencyMS     int     `json:"latency_ms"`
	ExitIP        string  `json:"exit_ip"`
	DownloadBytes int64   `json:"download_bytes"`
	DownloadMS    int64   `json:"download_ms"`
	Mbps          float64 `json:"mbps"`
}

// cloudHostBackend is the shared core in the app and a fake in tests.
type cloudHostBackend struct {
	scan     func(context.Context, cloudhost.Target) (cloudhost.HostKey, error)
	connect  func(context.Context, cloudhost.Target) (cloudHostSession, error)
	probe    func(config.Line) (cloudHostMeasurement, error)
	readFile func(string) ([]byte, error)
}

func coreCloudHostConnect(ctx context.Context, t cloudhost.Target) (cloudHostSession, error) {
	s, err := cloudhost.Connect(ctx, t)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// cloudHostUI is one modal step at a time on the tray thread.
type cloudHostUI interface {
	// form returns false when the user cancels.
	form(title, hint string, fields []formField, action string) bool
	confirm(title, body string) bool
	notice(title, body string)
	// run shows progress until work returns. Cancel cancels ctx when
	// cancellable; run still waits for work, which rolls back first.
	run(title, cancel string, cancellable bool, work func(ctx context.Context, status func(string)) error) error
	save(catalogEdit) error
}

type cloudHostDraft struct {
	host, sshPort, user              string
	useKey                           bool
	password, privateKey, passphrase string
	keyFile                          string
}

func (d *cloudHostDraft) forget() {
	d.password, d.privateKey, d.passphrase = "", "", ""
}

const cloudHostTitle = "添加我的云主机"

func cloudHostDisclosure() string {
	return "我的云主机（只在你使用时）\n\n" +
		"· 只有你使用「我的云主机」时，XDial 才会用你填写的账号经 SSH 登录你的服务器；密码和私钥只在这次设置的内存里使用，不保存，也不写进日志。你确认改动后，服务器会从 sing-box 官方软件源（deb.sagernet.org）下载并安装 sing-box（如果还没有），并新建一个独立的代理服务。\n" +
		"· 部署后的测试经这台服务器发出三项 HTTPS 请求：访问 www.gstatic.com 检查能否连通（几十字节）；访问 Cloudflare 的 1.1.1.1 查询出口 IP（不到 1 KB）；从 speed.cloudflare.com 下载测速（最多约 10 MB、最长 12 秒）。每次「重新测试」都会再做一遍。\n" +
		"· 这些服务看到的是你服务器的 IP 地址、请求时间和所访问的地址；请求里没有你的 SSH 账号、密码或线路密钥。测速会同时用掉服务器和这台设备的流量。\n\n" +
		"先支持 Ubuntu 20.04+ 和 Debian 12+（amd64、arm64），需要 root 或 sudo 权限。不会修改当前连接。是否继续？"
}

func (d *cloudHostDraft) serverFields() []formField {
	auth := 0
	if d.useKey {
		auth = 1
	}
	return []formField{
		{Label: "地址", Value: d.host, Cue: "IP 或域名"},
		{Label: "SSH 端口", Value: d.sshPort},
		{Label: "用户名", Value: d.user},
		{Label: "登录方式", Choices: []string{"密码", "私钥"}, Selected: auth},
	}
}

func (d *cloudHostDraft) readServer(f []formField) error {
	if len(f) != 4 || f[3].Selected < 0 || f[3].Selected > 1 {
		return editInvalid
	}
	d.host, d.sshPort, d.user = strings.TrimSpace(f[0].Value), strings.TrimSpace(f[1].Value), strings.TrimSpace(f[2].Value)
	d.useKey = f[3].Selected == 1
	if d.host == "" || d.user == "" {
		return errors.New("请填写服务器地址和用户名")
	}
	if p, err := strconv.Atoi(d.sshPort); err != nil || p < 1 || p > 65535 {
		return errors.New("请填写 1–65535 之间的 SSH 端口")
	}
	return nil
}

func (d *cloudHostDraft) credentialFields() []formField {
	if !d.useKey {
		return []formField{{Label: "密码", Secret: true}}
	}
	return []formField{
		{Label: "私钥（粘贴 -----BEGIN … PRIVATE KEY-----）", Multiline: true},
		{Label: "或从文件读取私钥（本机完整路径，可留空）", Value: d.keyFile},
		{Label: "私钥密码短语（如有）", Secret: true},
		{Label: "sudo 密码（非 root 且需要时）", Secret: true},
	}
}

func (d *cloudHostDraft) readCredentials(f []formField, readFile func(string) ([]byte, error)) error {
	defer clear(f)
	if !d.useKey {
		if len(f) != 1 {
			return editInvalid
		}
		d.password = f[0].Value
		if d.password == "" {
			return errors.New("请填写密码")
		}
		return nil
	}
	if len(f) != 4 {
		return editInvalid
	}
	key := strings.TrimSpace(strings.ReplaceAll(f[0].Value, "\r\n", "\n"))
	d.keyFile = strings.TrimSpace(f[1].Value)
	if key == "" && d.keyFile != "" {
		if readFile == nil {
			return errors.New("无法读取私钥文件")
		}
		data, err := readFile(d.keyFile)
		if err != nil || len(data) == 0 || len(data) > 64<<10 {
			clear(data)
			return errors.New("无法读取私钥文件，请检查路径")
		}
		key = strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
		clear(data)
	}
	if key == "" {
		return errors.New("请粘贴私钥，或填写私钥文件路径")
	}
	d.privateKey, d.passphrase, d.password = key, f[2].Value, f[3].Value
	return nil
}

// target builds the request. Only the fingerprint the user confirmed may
// accompany credentials; a scan sends none.
func (d *cloudHostDraft) target(fingerprint string) cloudhost.Target {
	port, _ := strconv.Atoi(d.sshPort)
	t := cloudhost.Target{Host: d.host, Port: port, User: d.user}
	if fingerprint == "" {
		return t
	}
	t.HostKeyFingerprint = fingerprint
	if d.useKey {
		t.PrivateKey, t.Passphrase = d.privateKey, d.passphrase
	}
	// With a key, sudo may still need the login password.
	t.Password = d.password
	return t
}

func cloudHostError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "已取消"
	}
	return cloudhost.AsError(err).Message
}

func cloudHostFingerprint(k cloudhost.HostKey) string {
	file := k.File
	if file == "" {
		file = "/etc/ssh/ssh_host_ed25519_key.pub"
	}
	return fmt.Sprintf("%s\n密钥类型　%s\n\n还没有发送密码或私钥。请在云服务商控制台或服务器上核对这串指纹，例如在服务器上运行 ssh-keygen -lf %s。指纹不一致时不要继续。\n\n指纹一致，登录并检查？", k.Fingerprint, k.Algorithm, file)
}

func cloudHostPrivilege(p string) string {
	switch p {
	case "root":
		return "root"
	case "sudo":
		return "sudo（免密码）"
	case "sudo-password":
		return "sudo（使用登录密码）"
	}
	return "没有管理员权限"
}

func cloudHostReport(r cloudhost.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "系统　%s\r\n架构　%s\r\n权限　%s", r.System, r.Architecture, cloudHostPrivilege(r.Privilege))
	if r.SingBoxVersion != "" {
		fmt.Fprintf(&b, "\r\nsing-box　%s", r.SingBoxVersion)
	}
	if len(r.Blocking) > 0 {
		b.WriteString("\r\n\r\n无法在这台服务器上设置")
		for _, i := range r.Blocking {
			b.WriteString("\r\n· " + i.Message)
		}
	}
	if r.Existing != nil && len(r.Blocking) == 0 {
		fmt.Fprintf(&b, "\r\n\r\n这台服务器已有 XDial 代理（端口 %d）。保持这个端口会直接使用它。", r.Existing.Port)
	}
	if len(r.Notes) > 0 {
		b.WriteString("\r\n\r\n注意")
		for _, i := range r.Notes {
			b.WriteString("\r\n· " + i.Message)
		}
	}
	return b.String()
}

func cloudHostPort(value string) (int, error) {
	p, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || p < 1024 || p > 65535 {
		return 0, errors.New("请填写 1024–65535 之间的端口")
	}
	return p, nil
}

func cloudHostPlan(p cloudhost.Plan) (title, body string) {
	var b strings.Builder
	title = "将在服务器上做这些改动"
	if len(p.Steps) == 0 {
		b.WriteString("不需要改动，直接使用已有的代理。\n")
	}
	for i, s := range p.Steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, s.Title)
		if s.Detail != "" {
			b.WriteString("　 " + s.Detail + "\n")
		}
	}
	fmt.Fprintf(&b, "\n代理端口　%d（Shadowsocks 2022，TCP 和 UDP）\n", p.Port)
	b.WriteString("不会修改 SSH、默认路由或已有服务，也不会关闭防火墙。任何一步失败或你取消时，会撤销本次所做的改动。\n\n")
	b.WriteString("请保持 XDial 打开和网络连接。如果中途断开，服务器上可能留下这次的部分改动；下次连接这台服务器设置时，会先撤销它们再继续。\n\n")
	if p.Reuse {
		b.WriteString("使用已有代理？")
	} else {
		b.WriteString("确认并部署？")
	}
	return title, b.String()
}

func cloudHostStatus(s string) string {
	switch s {
	case "running":
		return "进行中"
	case "done":
		return "完成"
	case "failed":
		return "失败"
	case "rolling_back":
		return "正在撤销"
	case "rolled_back":
		return "已撤销"
	}
	return s
}

// cloudHostProgress shows one row per step with its latest status, in the
// order steps started, like the Mac stepProgress.
func cloudHostProgress(plan cloudhost.Plan, events []cloudhost.Event) string {
	title := func(id string) string {
		for _, s := range plan.Steps {
			if s.ID == id {
				return s.Title
			}
		}
		if id == "prepare" {
			return "准备配置目录"
		}
		return id
	}
	var order []string
	latest := map[string]cloudhost.Event{}
	for _, e := range events {
		if _, ok := latest[e.Step]; !ok {
			order = append(order, e.Step)
		}
		latest[e.Step] = e
	}
	var b strings.Builder
	b.WriteString("正在部署")
	for _, id := range order {
		e := latest[id]
		b.WriteString("\r\n" + title(id) + " · " + cloudHostStatus(e.Status))
		if e.Message != "" {
			b.WriteString("\r\n　 " + e.Message)
		}
	}
	return b.String()
}

func cloudHostMeasured(r cloudhost.Result, m cloudHostMeasurement) string {
	speed := "未测得"
	if m.Mbps > 0 {
		speed = fmt.Sprintf("%.1f Mbps", m.Mbps)
	}
	text := fmt.Sprintf("已经由新代理访问 HTTPS 成功\r\nHTTPS 延迟　%d ms\r\n下载速度　%s", m.LatencyMS, speed)
	if m.ExitIP != "" {
		text += "\r\n出口 IP　" + m.ExitIP
	}
	return text + fmt.Sprintf("\r\n地址　%s:%d\r\n\r\n这是这次实际测得的结果。网络状况变化后可能不同，XDial 不能保证长期稳定可用。保存后它是一条普通线路，不会自动加入任何场景。", r.Server, r.Port)
}

func cloudHostDefaultName(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return "云主机"
	}
	return safeLabel("云主机 · " + host)
}

// cloudHostLine is the probe input and the saved line, like Line(cloudHost:).
func cloudHostLine(r cloudhost.Result) config.Line {
	return config.Line{ID: "cloud-host-check", Name: "check", Type: config.LineTypeShadowsocks, Enabled: true, SSServer: r.Server, SSPort: r.Port, SSMethod: r.Method, SSPass: r.Password}
}

// cloudHostEdit stores the proxy key in the encrypted library through the
// normal endpoint editor, which validates the server, port and key length.
func cloudHostEdit(name string, r cloudhost.Result) (catalogEdit, error) {
	l := cloudHostLine(r)
	l.Name = name
	fields := endpointFields(config.LineTypeShadowsocks, l)
	fields[3].Value = r.Password
	check := config.Line{Type: config.LineTypeShadowsocks}
	if err := setEndpoint(&check, fields); err != nil {
		clear(fields)
		return catalogEdit{}, err
	}
	if check.SSMethod != r.Method {
		clear(fields)
		return catalogEdit{}, errors.New("服务器返回了不支持的加密方式")
	}
	return catalogEdit{op: "endpoint", protocol: config.LineTypeShadowsocks, fields: fields}, nil
}

// runCloudHost drives the whole flow. It returns the saved line name, or ""
// when nothing was saved.
func runCloudHost(ui cloudHostUI, b cloudHostBackend) string {
	if !ui.confirm(cloudHostTitle, cloudHostDisclosure()) {
		return ""
	}
	d := cloudHostDraft{sshPort: "22", user: "root"}
	defer d.forget()
	var session cloudHostSession
	closeSession := func() {
		if session != nil {
			session.Close()
			session = nil
		}
	}
	defer closeSession()
	for {
		fields := d.serverFields()
		if !ui.form(cloudHostTitle, "先核对服务器指纹，再发送密码或私钥。", fields, "下一步") {
			return ""
		}
		if err := d.readServer(fields); err != nil {
			ui.notice(cloudHostTitle, err.Error())
			continue
		}
		creds := d.credentialFields()
		if !ui.form(cloudHostTitle+" · "+d.host, "仅保存在本次设置的内存中，不写入配置或日志。", creds, "下一步：核对服务器指纹") {
			clear(creds)
			d.forget()
			continue
		}
		if err := d.readCredentials(creds, b.readFile); err != nil {
			ui.notice(cloudHostTitle, err.Error())
			d.forget()
			continue
		}
		var key cloudhost.HostKey
		err := ui.run("核对服务器指纹", "取消", true, func(ctx context.Context, status func(string)) error {
			status("正在读取服务器指纹，还没有发送密码或私钥…")
			var e error
			key, e = b.scan(ctx, d.target(""))
			return e
		})
		if err != nil {
			ui.notice("核对服务器指纹", cloudHostError(err))
			d.forget()
			continue
		}
		if !ui.confirm("核对服务器指纹", cloudHostFingerprint(key)) {
			d.forget()
			continue
		}
		name, done := cloudHostInspect(ui, b, &d, key, &session, closeSession)
		if done {
			return name
		}
		d.forget()
	}
}

// cloudHostInspect signs in with the confirmed key and runs review, deploy
// and verification. done=false returns to the server form.
func cloudHostInspect(ui cloudHostUI, b cloudHostBackend, d *cloudHostDraft, key cloudhost.HostKey, session *cloudHostSession, closeSession func()) (string, bool) {
	for {
		closeSession()
		var report cloudhost.Report
		err := ui.run("检查服务器", "取消", true, func(ctx context.Context, status func(string)) error {
			status("正在只读检查服务器，不会做任何改动…")
			s, e := b.connect(ctx, d.target(key.Fingerprint))
			if e != nil {
				return e
			}
			if report, e = s.Inspect(ctx); e != nil {
				s.Close()
				return e
			}
			*session = s
			return nil
		})
		if err != nil {
			ui.notice("检查服务器", cloudHostError(err))
			return "", false
		}
		if len(report.Blocking) > 0 {
			ui.notice("无法在这台服务器上设置", strings.ReplaceAll(cloudHostReport(report), "\r\n", "\n"))
			return "", false
		}
		port := strconv.Itoa(report.SuggestedPort)
		for {
			fields := []formField{{Label: "服务器", Value: cloudHostReport(report), ReadOnly: true, Multiline: true}, {Label: "代理端口（Shadowsocks 2022，TCP 和 UDP）", Value: port, Cue: "1024–65535"}}
			if !ui.form("检查结果 · "+d.host, "只读检查已完成，服务器还没有任何改动。", fields, "生成改动清单") {
				return "", true
			}
			port = strings.TrimSpace(fields[1].Value)
			p, err := cloudHostPort(port)
			if err != nil {
				ui.notice("代理端口", err.Error())
				continue
			}
			plan, err := (*session).Plan(p)
			if err != nil {
				ui.notice("代理端口", cloudHostError(err))
				continue
			}
			// Deploy exactly the port the user reviewed.
			if plan.Port != p {
				ui.notice("代理端口", "端口已更改，请按新端口重新生成改动清单。")
				continue
			}
			title, body := cloudHostPlan(plan)
			if !ui.confirm(title, body) {
				continue
			}
			var result cloudhost.Result
			err = ui.run("正在部署", "取消并撤销", true, func(ctx context.Context, status func(string)) error {
				var events []cloudhost.Event
				status(cloudHostProgress(plan, nil))
				var e error
				result, e = (*session).Deploy(ctx, plan.Port, func(ev cloudhost.Event) {
					events = append(events, ev)
					status(cloudHostProgress(plan, events))
				})
				return e
			})
			if err != nil {
				// The engine already rolled back; inspect again so the
				// review is current, as on the Mac.
				ui.notice("部署没有完成", cloudHostError(err))
				break
			}
			// SSH is no longer needed: forget it before the HTTPS test.
			closeSession()
			d.forget()
			return cloudHostVerify(ui, b, d.host, result), true
		}
	}
}

func cloudHostVerify(ui cloudHostUI, b cloudHostBackend, host string, result cloudhost.Result) string {
	name := cloudHostDefaultName(host)
	for {
		var m cloudHostMeasurement
		err := ui.run("测试线路", "", false, func(context.Context, func(string)) error {
			var e error
			m, e = b.probe(cloudHostLine(result))
			return e
		})
		if err != nil {
			body := cloudHostError(err) + fmt.Sprintf("\n\n需要放行的端口　%d（TCP、UDP）\n在服务商控制台放行端口后点「是」重新测试（会再次经服务器下载最多约 10 MB）。测试通过之前不会保存这条线路。\n\n现在重新测试？", result.Port)
			if ui.confirm("服务已在服务器上运行，但还没能经它访问 HTTPS", body) {
				continue
			}
			return ""
		}
		for {
			fields := []formField{{Label: "测试结果", Value: cloudHostMeasured(result, m), ReadOnly: true, Multiline: true}, {Label: "线路名称", Value: name}}
			if !ui.form("已经由新代理访问 HTTPS 成功", "保存后可以在场景里选择这条线路。", fields, "保存线路") {
				return ""
			}
			name = strings.TrimSpace(fields[1].Value)
			if name == "" {
				name = cloudHostDefaultName(host)
			}
			edit, err := cloudHostEdit(name, result)
			if err == nil {
				err = ui.save(edit)
				clear(edit.fields)
			}
			if err != nil {
				// The proxy already runs on the server. Keep the result so
				// the user can save again once the library is writable.
				ui.notice("保存线路", err.Error())
				continue
			}
			ui.notice("保存线路", "已保存。可以在场景里选择这条线路。")
			return name
		}
	}
}
