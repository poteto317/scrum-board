package mysqlconfig

import (
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func assertStandardDriverFlags(t *testing.T, cfg *mysql.Config) {
	t.Helper()
	if !cfg.ParseTime || cfg.Loc != time.UTC || !cfg.InterpolateParams {
		t.Fatalf("standard flags: ParseTime=%v Loc=%v InterpolateParams=%v", cfg.ParseTime, cfg.Loc, cfg.InterpolateParams)
	}
}

func TestApplyStandardDriverFlags(t *testing.T) {
	cfg := mysql.NewConfig()
	ApplyStandardDriverFlags(cfg)
	assertStandardDriverFlags(t, cfg)
}

func TestFromDBEnv_TCPDefaults(t *testing.T) {
	cfg := FromDBEnv(func(string) string { return "" })
	if cfg.Net != "tcp" {
		t.Fatalf("Net = %q, want tcp", cfg.Net)
	}
	if cfg.Addr != "127.0.0.1:3307" {
		t.Fatalf("Addr = %q, want 127.0.0.1:3307", cfg.Addr)
	}
	if cfg.User != "scrum" || cfg.Passwd != "scrum_dev" || cfg.DBName != "scrumboard" {
		t.Fatalf("unexpected credentials/db: user=%q passwd=%q db=%q", cfg.User, cfg.Passwd, cfg.DBName)
	}
	assertStandardDriverFlags(t, cfg)
	dsn := cfg.FormatDSN()
	if !strings.Contains(dsn, "tcp(127.0.0.1:3307)") {
		t.Fatalf("DSN %q should use tcp address", dsn)
	}
}

func TestFromDBEnv_TCPFromEnv(t *testing.T) {
	env := map[string]string{
		"DB_ADDRESS":  "db.example:3306",
		"DB_USER":     "app",
		"DB_PASSWORD": "secret",
		"DB_NAME":     "prod",
	}
	cfg := FromDBEnv(func(k string) string { return env[k] })
	if cfg.Net != "tcp" || cfg.Addr != "db.example:3306" {
		t.Fatalf("Net=%q Addr=%q", cfg.Net, cfg.Addr)
	}
	if cfg.User != "app" || cfg.Passwd != "secret" || cfg.DBName != "prod" {
		t.Fatalf("unexpected overrides")
	}
	assertStandardDriverFlags(t, cfg)
}

func TestFromDBEnv_UnixSocket(t *testing.T) {
	socket := "/cloudsql/my-project:asia-northeast1:scrum-db"
	env := map[string]string{"DB_SOCKET": socket}
	cfg := FromDBEnv(func(k string) string { return env[k] })
	if cfg.Net != "unix" {
		t.Fatalf("Net = %q, want unix", cfg.Net)
	}
	if cfg.Addr != socket {
		t.Fatalf("Addr = %q, want %q", cfg.Addr, socket)
	}
	assertStandardDriverFlags(t, cfg)
	dsn := cfg.FormatDSN()
	if !strings.Contains(dsn, "unix("+socket+")") {
		t.Fatalf("DSN %q should use unix socket", dsn)
	}
}

func TestFromDBEnv_SocketOverridesAddress(t *testing.T) {
	env := map[string]string{
		"DB_SOCKET":  "/cloudsql/proj:region:inst",
		"DB_ADDRESS": "ignored:3306",
	}
	cfg := FromDBEnv(func(k string) string { return env[k] })
	if cfg.Net != "unix" {
		t.Fatalf("expected unix when DB_SOCKET is set")
	}
	if cfg.Addr != env["DB_SOCKET"] {
		t.Fatalf("Addr should be socket path, got %q", cfg.Addr)
	}
}

func TestFromDBEnv_EmptySocketUsesTCP(t *testing.T) {
	env := map[string]string{
		"DB_SOCKET":  "   ",
		"DB_ADDRESS": "10.0.0.1:3306",
	}
	cfg := FromDBEnv(func(k string) string { return env[k] })
	if cfg.Net != "tcp" || cfg.Addr != "10.0.0.1:3306" {
		t.Fatalf("whitespace socket should fall back to tcp: Net=%q Addr=%q", cfg.Net, cfg.Addr)
	}
}

func TestForCLI_ImportDSN(t *testing.T) {
	cfg, err := ForCLI(func(k string) string {
		if k == "KANBAN_IMPORT_DSN" {
			return "user:pass@tcp(127.0.0.1:3307)/scrumboard?parseTime=true&interpolateParams=false"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBName != "scrumboard" || cfg.Addr != "127.0.0.1:3307" {
		t.Fatalf("unexpected cfg: db=%q addr=%q", cfg.DBName, cfg.Addr)
	}
	assertStandardDriverFlags(t, cfg)
}

func TestForServer_AppliesStandardFlags(t *testing.T) {
	cfg := ForServer(func(string) string { return "" })
	assertStandardDriverFlags(t, cfg)
	if cfg.Timeout == 0 {
		t.Fatal("ForServer should set dial timeout")
	}
}

func TestForCLI_InvalidDSN(t *testing.T) {
	_, err := ForCLI(func(k string) string {
		if k == "KANBAN_IMPORT_DSN" {
			return "not-a-dsn"
		}
		return ""
	})
	if err == nil || !strings.Contains(err.Error(), "KANBAN_IMPORT_DSN") {
		t.Fatalf("err=%v", err)
	}
}

func TestForCLI_DBEnvUnix(t *testing.T) {
	cfg, err := ForCLI(func(k string) string {
		switch k {
		case "DB_SOCKET":
			return "/cloudsql/proj:asia:db"
		case "DB_USER":
			return "app"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Net != "unix" || cfg.Addr != "/cloudsql/proj:asia:db" || cfg.User != "app" {
		t.Fatalf("unix cfg: net=%q addr=%q user=%q", cfg.Net, cfg.Addr, cfg.User)
	}
	assertStandardDriverFlags(t, cfg)
}

func TestFromDBEnv_TLSOffByDefault(t *testing.T) {
	cfg := FromDBEnv(func(k string) string {
		if k == "DB_ADDRESS" {
			return "db.example:4000"
		}
		return ""
	})
	if cfg.TLSConfig != "" {
		t.Fatalf("TLSConfig = %q, want empty when DB_TLS is unset", cfg.TLSConfig)
	}
	if strings.Contains(cfg.FormatDSN(), "tls=") {
		t.Fatalf("DSN %q should not set tls", cfg.FormatDSN())
	}
}

func TestFromDBEnv_TLSOn(t *testing.T) {
	for _, v := range []string{"true", "1", "TRUE", " true ", "ture"} {
		env := map[string]string{
			"DB_ADDRESS": "gateway01.ap-northeast-1.prod.aws.tidbcloud.com:4000",
			"DB_USER":    "abc123.scrum",
			"DB_TLS":     v,
		}
		cfg := FromDBEnv(func(k string) string { return env[k] })
		if cfg.Net != "tcp" || cfg.TLSConfig != "true" {
			t.Fatalf("DB_TLS=%q: Net=%q TLSConfig=%q, want tcp/true", v, cfg.Net, cfg.TLSConfig)
		}
		dsn := cfg.FormatDSN()
		if !strings.Contains(dsn, "tls=true") {
			t.Fatalf("DB_TLS=%q: DSN %q should contain tls=true", v, dsn)
		}
		// The DSN must round-trip and the driver must check the certificate against the host name.
		parsed, err := mysql.ParseDSN(dsn)
		if err != nil {
			t.Fatalf("DB_TLS=%q: ParseDSN: %v", v, err)
		}
		if parsed.TLS == nil || parsed.TLS.InsecureSkipVerify {
			t.Fatalf("DB_TLS=%q: TLS should verify the server certificate", v)
		}
		if parsed.TLS.ServerName != "gateway01.ap-northeast-1.prod.aws.tidbcloud.com" {
			t.Fatalf("DB_TLS=%q: ServerName = %q", v, parsed.TLS.ServerName)
		}
		assertStandardDriverFlags(t, cfg)
	}
}

func TestFromDBEnv_TLSExplicitOff(t *testing.T) {
	for _, v := range []string{"false", "0", "FALSE", "  "} {
		env := map[string]string{"DB_ADDRESS": "db.example:4000", "DB_TLS": v}
		cfg := FromDBEnv(func(k string) string { return env[k] })
		if cfg.TLSConfig != "" {
			t.Fatalf("DB_TLS=%q: TLSConfig = %q, want empty", v, cfg.TLSConfig)
		}
	}
}

func TestFromDBEnv_TLSIgnoredForSocket(t *testing.T) {
	env := map[string]string{"DB_SOCKET": "/cloudsql/proj:region:inst", "DB_TLS": "true"}
	cfg := FromDBEnv(func(k string) string { return env[k] })
	if cfg.Net != "unix" || cfg.TLSConfig != "" {
		t.Fatalf("socket: Net=%q TLSConfig=%q, want unix and no TLS", cfg.Net, cfg.TLSConfig)
	}
}

func TestForServerAndCLI_KeepTLS(t *testing.T) {
	env := map[string]string{"DB_ADDRESS": "db.example:4000", "DB_TLS": "true"}
	getenv := func(k string) string { return env[k] }
	if cfg := ForServer(getenv); cfg.TLSConfig != "true" {
		t.Fatalf("ForServer TLSConfig = %q", cfg.TLSConfig)
	}
	cfg, err := ForCLI(getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TLSConfig != "true" {
		t.Fatalf("ForCLI TLSConfig = %q", cfg.TLSConfig)
	}
}
