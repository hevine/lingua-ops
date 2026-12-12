package config

import "testing"

// 非回环监听意味着治理台会把明文上游 Key 暴露给局域网，必须强制管理令牌。
func TestLoadRequiresAdminTokenOnNonLoopback(t *testing.T) {
	cases := []struct {
		name    string
		addr    string
		token   string
		wantErr bool
	}{
		{name: "loopback 无令牌允许", addr: "127.0.0.1:8787", token: "", wantErr: false},
		{name: "localhost 无令牌允许", addr: "localhost:8787", token: "", wantErr: false},
		{name: "非回环无令牌拒绝", addr: "0.0.0.0:8787", token: "", wantErr: true},
		{name: "非回环空主机拒绝", addr: ":8787", token: "", wantErr: true},
		{name: "非回环短令牌拒绝", addr: "192.168.1.10:8787", token: "short", wantErr: true},
		{name: "非回环足够长令牌允许", addr: "0.0.0.0:8787", token: "0123456789abcdef0123", wantErr: false}, // gitleaks:allow 测试假值，非真实令牌
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_DATA_DIR", t.TempDir())
			t.Setenv("APP_ENV", "dev")
			t.Setenv("APP_ADDR", tc.addr)
			t.Setenv("APP_API_TOKEN", tc.token)
			_, err := Load()
			if tc.wantErr && err == nil {
				t.Fatalf("addr=%q token=%q 期望报错，实际通过", tc.addr, tc.token)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("addr=%q token=%q 期望通过，实际报错: %v", tc.addr, tc.token, err)
			}
		})
	}
}

// 默认值必须是回环，避免用户什么都不配就监听全网卡。
func TestLoadDefaultsToLoopback(t *testing.T) {
	t.Setenv("APP_DATA_DIR", t.TempDir())
	t.Setenv("APP_ENV", "dev")
	t.Setenv("APP_ADDR", "")
	t.Setenv("APP_API_TOKEN", "")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:8787" {
		t.Fatalf("默认监听地址应为回环，得到 %q", cfg.Addr)
	}
}
