package server

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config 全局配置。默认值与 Python 版 app/core/config.py 保持一致。
type Config struct {
	Host           string
	Port           int
	Debug          bool
	DatabaseURL    string
	SecretKey      string
	TokenHours     int
	FernetKey      string
	AdminUsername  string
	AdminPassword  string
	SyncCron       string
	OpTimeout      int
	PollInterval   int
	MaxWorkers     int
	ECSQPS         float64
	BaseDir        string
	DataDir        string
	StaticDir      string
}

// loadDotEnv 读取简单 KEY=VALUE 格式的 .env；已存在的系统环境变量优先。
func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		i := strings.Index(line, "=")
		if i < 0 {
			continue
		}
		key := strings.TrimSpace(line[:i])
		val := strings.TrimSpace(line[i+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return sc.Err()
}

func envStr(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func envFloat(key string, def float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return def
	}
	return f
}

func envBool(key string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "yes"
}

func LoadConfig(baseDir string) (*Config, error) {
	if err := loadDotEnv(filepath.Join(baseDir, ".env")); err != nil {
		return nil, err
	}
	c := &Config{
		Host:          envStr("OPS_HOST", "0.0.0.0"),
		Port:          envInt("OPS_PORT", 8000),
		Debug:         envBool("OPS_DEBUG", false),
		DatabaseURL:   envStr("OPS_DATABASE_URL", "mysql+pymysql://opscenter:opscenter123@127.0.0.1:3306/ops_center?charset=utf8mb4"),
		SecretKey:     envStr("OPS_SECRET_KEY", "please-change-this-to-a-random-32-bytes-string"),
		TokenHours:    envInt("OPS_TOKEN_EXPIRE_HOURS", 12),
		FernetKey:     envStr("OPS_FERNET_KEY", ""),
		AdminUsername: envStr("OPS_ADMIN_USERNAME", "admin"),
		AdminPassword: envStr("OPS_ADMIN_PASSWORD", "Admin@12345"),
		SyncCron:      envStr("OPS_SYNC_CRON", "30 8 * * *"),
		OpTimeout:     envInt("OPS_OP_TIMEOUT", 600),
		PollInterval:  envInt("OPS_REFRESH_POLL_INTERVAL", 60),
		MaxWorkers:    envInt("OPS_MAX_WORKERS", 8),
		ECSQPS:        envFloat("OPS_ECS_QPS", 5),
		BaseDir:       baseDir,
		DataDir:       filepath.Join(baseDir, "data"),
		StaticDir:     filepath.Join(baseDir, "web", "dist"),
	}
	if c.ECSQPS <= 0 {
		c.ECSQPS = 5
	}
	if c.TokenHours <= 0 {
		c.TokenHours = 12
	}
	if strings.HasPrefix(c.DatabaseURL, "sqlite") {
		return nil, fmt.Errorf("当前 Go 版本仅支持 MySQL 数据库，请保持 OPS_DATABASE_URL 为 mysql 连接串")
	}
	return c, nil
}

// mysqlDSN 将 SQLAlchemy 风格连接串转换为 go-sql-driver/mysql DSN。
func mysqlDSN(url string) (string, error) {
	s := strings.TrimPrefix(url, "mysql+pymysql://")
	s = strings.TrimPrefix(s, "mysql://")
	i := strings.Index(s, "/")
	if i <= 0 {
		return "", fmt.Errorf("OPS_DATABASE_URL 格式非法: %s", url)
	}
	userinfo := s[:i]
	rest := s[i+1:]
	query := ""
	if q := strings.Index(rest, "?"); q >= 0 {
		query = rest[q+1:]
		rest = rest[:q]
	}
	at := strings.Index(userinfo, "@")
	if at <= 0 {
		return "", fmt.Errorf("OPS_DATABASE_URL 缺少用户名: %s", url)
	}
	cred, hostport := userinfo[:at], userinfo[at+1:]
	colon := strings.Index(cred, ":")
	if colon <= 0 {
		return "", fmt.Errorf("OPS_DATABASE_URL 缺少密码: %s", url)
	}
	user, pass := cred[:colon], cred[colon+1:]
	hostParts := strings.SplitN(hostport, ":", 2)
	host, port := hostParts[0], "3306"
	if len(hostParts) == 2 {
		port = hostParts[1]
	}
	parts := strings.Split(query, "&")
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" && !strings.HasPrefix(p, "charset=") {
			kept = append(kept, p)
		}
	}
	suffix := "?charset=utf8mb4&parseTime=true&loc=UTC&timeout=10s"
	if extra := strings.Join(kept, "&"); extra != "" {
		suffix += "&" + extra
	}
	return fmt.Sprintf("%s:%s@tcp(%s:%s)/%s%s", user, pass, host, port, rest, suffix), nil
}
