package server

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Context 提供轻量 HTTP 上下文，替代 gin.Context（避免 Go 1.18 下第三方框架依赖冲突）。
type Context struct {
	W      http.ResponseWriter
	R      *http.Request
	Params map[string]string
	values map[string]any
	status int
}

func (c *Context) JSON(status int, v any) {
	if c.status != 0 {
		status = c.status
	}
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.WriteHeader(status)
	_ = json.NewEncoder(c.W).Encode(v)
}

func (c *Context) Status(code int) { c.status = code; c.W.WriteHeader(code) }

func (c *Context) Param(name string) string {
	if c.Params == nil {
		return ""
	}
	return c.Params[name]
}

func (c *Context) Query(name string) string { return c.R.URL.Query().Get(name) }

func (c *Context) QueryInt(name string, def int) int {
	v := c.Query(name)
	if v == "" {
		return def
	}
	n, err := parseInt(v)
	if err != nil {
		return def
	}
	return int(n)
}

func (c *Context) QueryBool(name string, def bool) bool {
	v := c.Query(name)
	if v == "" {
		return def
	}
	return v == "1" || v == "true" || v == "True"
}

func (c *Context) GetHeader(name string) string { return c.R.Header.Get(name) }

func (c *Context) ClientIP() string {
	if v := c.GetHeader("X-Forwarded-For"); v != "" {
		return strings.TrimSpace(strings.Split(v, ",")[0])
	}
	if v := c.GetHeader("X-Real-IP"); v != "" {
		return strings.TrimSpace(v)
	}
	host, _, err := net.SplitHostPort(c.R.RemoteAddr)
	if err == nil {
		return host
	}
	return c.R.RemoteAddr
}

func (c *Context) ShouldBindJSON(dst any) error {
	body, err := io.ReadAll(io.LimitReader(c.R.Body, 2<<20))
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return json.Unmarshal([]byte("{}"), dst)
	}
	return json.Unmarshal(body, dst)
}

func (c *Context) Set(key string, v any) {
	if c.values == nil {
		c.values = map[string]any{}
	}
	c.values[key] = v
}

func (c *Context) Get(key string) (any, bool) {
	v, ok := c.values[key]
	return v, ok
}

func (c *Context) File(path string) { http.ServeFile(c.W, c.R, path) }

// Middleware 中间件：返回 false 表示终止请求。
type Middleware func(*Context) bool

type route struct {
	method  string
	parts   []string
	handler HandlerFunc
	mws     []Middleware
}

type HandlerFunc func(*Context)

type Router struct {
	routes      []route
	global      []Middleware
	noRoute     HandlerFunc
	staticDir   string
}

func NewRouter() *Router { return &Router{} }

func (r *Router) Use(mw ...Middleware) { r.global = append(r.global, mw...) }

func (r *Router) add(method, pattern string, h HandlerFunc, mws []Middleware) {
	r.routes = append(r.routes, route{
		method: method, parts: splitPath(pattern), handler: h, mws: mws,
	})
}

func (r *Router) Handle(method, pattern string, h HandlerFunc, mws ...Middleware) {
	r.add(method, pattern, h, mws)
}

func (r *Router) GET(p string, h HandlerFunc, mws ...Middleware)    { r.add("GET", p, h, mws) }
func (r *Router) POST(p string, h HandlerFunc, mws ...Middleware)   { r.add("POST", p, h, mws) }
func (r *Router) PUT(p string, h HandlerFunc, mws ...Middleware)    { r.add("PUT", p, h, mws) }
func (r *Router) DELETE(p string, h HandlerFunc, mws ...Middleware) { r.add("DELETE", p, h, mws) }

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return []string{}
	}
	return strings.Split(p, "/")
}

func matchRoute(parts, pathParts []string) (map[string]string, int, bool) {
	if len(parts) != len(pathParts) {
		return nil, 0, false
	}
	params := map[string]string{}
	score := 0
	for i, want := range parts {
		got := pathParts[i]
		if strings.HasPrefix(want, ":") {
			if got == "" {
				return nil, 0, false
			}
			params[strings.TrimPrefix(want, ":")] = got
			score++
		} else if want == got {
			score += 2
		} else {
			return nil, 0, false
		}
	}
	return params, score, true
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	pathParts := splitPath(req.URL.Path)
	var best *route
	bestScore := -1
	var bestParams map[string]string
	for i := range r.routes {
		rt := &r.routes[i]
		if rt.method != req.Method {
			continue
		}
		params, score, ok := matchRoute(rt.parts, pathParts)
		if ok && score > bestScore {
			best, bestScore, bestParams = rt, score, params
		}
	}
	if best != nil {
		c := &Context{W: w, R: req, Params: bestParams}
		for _, mw := range r.global {
			if !mw(c) {
				return
			}
		}
		for _, mw := range best.mws {
			if !mw(c) {
				return
			}
		}
		best.handler(c)
		return
	}
	if r.staticDir != "" && req.Method == "GET" && !strings.HasPrefix(req.URL.Path, "/api/") {
		target := filepath.Join(r.staticDir, filepath.Clean(strings.TrimPrefix(req.URL.Path, "/")))
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			http.ServeFile(w, req, target)
			return
		}
		http.ServeFile(w, req, filepath.Join(r.staticDir, "index.html"))
		return
	}
	failCtx := &Context{W: w, R: req}
	failCtx.JSON(http.StatusNotFound, map[string]string{"detail": "Not Found"})
}
