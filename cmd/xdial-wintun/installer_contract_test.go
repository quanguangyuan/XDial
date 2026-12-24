package main

import (
	"os"
	"strings"
	"testing"
)

func TestServiceInstallerRequiresElevationAndOffersRetry(t *testing.T) {
	b, err := os.ReadFile("installer/service.nsi")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"RequestExecutionLevel admin",
		"shell32::IsUserAnAdmin()",
		"-install-adapter",
		"以管理员身份运行",
		"UAC",
		"UAC 策略可能不会显示系统确认窗口",
		"/UPDATEONLY",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("service installer missing %q", want)
		}
	}
}

func TestInAppUpdateUsesInstalledService(t *testing.T) {
	b, err := os.ReadFile("update_install_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{
		"requestBrokerUpdate(path, rel)",
		"waitBrokerUpdate(image, rel)",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("in-app update missing %q", want)
		}
	}
	for _, forbidden := range []string{
		"ShellExecuteExW",
		"runas",
		"silentSetup",
	} {
		if strings.Contains(s, forbidden) {
			t.Fatalf("in-app update still contains %q", forbidden)
		}
	}
}
