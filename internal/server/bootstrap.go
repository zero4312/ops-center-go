package server

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"strings"
)

func OpenDB(cfg *Config) (*sql.DB, error) { return openDB(cfg) }

func OpenCryptor(cfg *Config) (*cryptor, error) {
	if cfg.FernetKey != "" {
		return newCryptor(cfg.FernetKey)
	}
	path := filepath.Join(cfg.DataDir, "secret.key")
	raw, err := os.ReadFile(path)
	if err == nil {
		c, err := newCryptor(string(raw))
		if err == nil {
			return c, nil
		}
	}
	// 兼容原 Python 项目中的密钥文件（便于直接复用本地数据库）
	legacy := filepath.Join(filepath.Dir(cfg.BaseDir), "center", "backend", "data", "secret.key")
	if raw, err := os.ReadFile(legacy); err == nil {
		if c, err := newCryptor(strings.TrimSpace(string(raw))); err == nil {
			_ = os.WriteFile(path, []byte(strings.TrimSpace(string(raw))), 0600)
			log.Println("[startup] 已复用原项目 Fernet 密钥文件")
			return c, nil
		}
	}
	key := generateFernetKey()
	if err := os.WriteFile(path, []byte(key), 0600); err != nil {
		return nil, err
	}
	log.Printf("[startup] 已生成新的 Fernet 密钥：%s", path)
	return newCryptor(key)
}

func NewServer(cfg *Config, db *sql.DB, crypt *cryptor) *Server {
	return &Server{cfg: cfg, db: db, crypt: crypt}
}

func (s *Server) EnsureAdmin() error {
	_, err := s.getUserByName(s.cfg.AdminUsername)
	if err == nil {
		return nil
	}
	_, err = s.db.Exec(`INSERT INTO users(username,password_hash,full_name,role,email,enabled,created_at) VALUES(?,?,?,?,?,1,?)`,
		s.cfg.AdminUsername, hashPassword(s.cfg.AdminPassword), "系统管理员", "admin", "", dbNow())
	return err
}

func (s *Server) InitScheduler()  { s.initScheduler() }
func (s *Server) StopScheduler()  { s.stopScheduler() }
func (s *Server) SetupRouter() *Router { return s.setupRouter() }
