package libbox

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestAndroidCountryServices(t *testing.T) {
	for _, tc := range []struct {
		name, primary, backup, code, source string
		failures                            int
	}{
		{"fast Tencent", `{"ret":0,"country":"中国","province":"上海市"}`, "", "CN", "tencent", 0},
		{"invalid province", `{"ret":0,"country":"中国"}`, "loc=HK", "HK", "cloudflare-trace", 1},
		{"transport failure", "", "loc=MO", "MO", "cloudflare-trace", 1},
		{"both invalid", "<html>", "loc=T1", "", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var e outboundCountryEvidence
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				start := time.Now()
				err := raceAndroidCountry(ctx, &e, func(ctx context.Context, ep outboundAddressProbeEndpoint) ([]byte, error) {
					if ep.lineResolved {
						if ep.destination.Fqdn != "r.inews.qq.com" {
							t.Error("unexpected primary", ep)
						}
						if tc.primary == "" {
							return nil, errors.New("private fixture error")
						}
						return []byte(tc.primary), nil
					}
					if ep.destination.Addr.String() != "1.1.1.1" || tc.backup == "" {
						t.Error("unexpected backup", ep)
					}
					return []byte(tc.backup), nil
				})
				if time.Since(start) != 0 {
					t.Error("fast success or failure waited for stagger")
				}
				if (err == nil) != (tc.code != "") || e.Code != tc.code || e.Endpoint != tc.source || len(e.Attempts) != tc.failures || strings.Contains(strings.Join(e.Attempts, ","), "private") {
					t.Fatalf("%+v: %+v %v", tc, e, err)
				}
			})
		})
	}
}

func TestAndroidCountryStaggerAndCancellation(t *testing.T) {
	for _, winner := range []string{"tencent", "cloudflare-trace", "timeout"} {
		t.Run(winner, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				var e outboundCountryEvidence
				start := time.Now()
				var primary, backup bool
				err := raceAndroidCountry(ctx, &e, func(ctx context.Context, ep outboundAddressProbeEndpoint) ([]byte, error) {
					if ep.lineResolved {
						primary = true
						if time.Since(start) != 0 {
							t.Error("Tencent did not start immediately")
						}
						if winner == "tencent" {
							time.Sleep(2 * time.Second)
							return []byte(`{"ret":0,"country":"日本"}`), nil
						}
					} else {
						backup = true
						if time.Since(start) != 1500*time.Millisecond {
							t.Error("wrong fallback delay", time.Since(start))
						}
						if winner == "cloudflare-trace" {
							return []byte("loc=HK"), nil
						}
					}
					<-ctx.Done()
					return nil, ctx.Err()
				})
				if !primary || !backup {
					t.Fatal("expected both probes")
				}
				if winner == "timeout" {
					if !errors.Is(err, context.DeadlineExceeded) || e.Code != "" || time.Since(start) != 8*time.Second {
						t.Fatal(e, err)
					}
					return
				}
				if err != nil || e.Endpoint != winner || time.Since(start) > 2*time.Second {
					t.Fatal(e, err, time.Since(start))
				}
			})
		})
	}
}

func TestAndroidCountryTencentMapping(t *testing.T) {
	for body, want := range map[string]string{
		`{"ret":0,"country":"中国","province":"上海市","city":"ignored"}`: "CN",
		`{"ret":0,"country":"中国","province":"广西壮族自治区"}`:              "CN",
		`{"ret":0,"country":"中国","province":"香港"}`:                   "HK",
		`{"ret":0,"country":"中国","province":"澳门特别行政区"}`:              "MO",
		`{"ret":0,"country":"中国","province":"台湾省"}`:                  "TW",
		`{"ret":0,"country":"新加坡"}`:                                  "SG",
		`{"ret":0,"country":"中国"}`:                                   "",
		`{"ret":0,"country":"中国","province":"未知"}`:                   "",
		`{"ret":0,"country":"未知"}`:                                   "",
		`{"ret":1,"country":"日本"}`:                                   "",
		`{"country":"日本"}`:                                           "",
	} {
		got, err := parseAndroidTencentCountry([]byte(body))
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%s: got %q (%v), want %q", body, got, err, want)
		}
	}
}
