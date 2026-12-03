package server

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// Provider 云厂商统一能力接口，对齐 Python 版 providers/base.py。
type Provider interface {
	TestConnection() (bool, string)
	ListECS() ([]CloudResource, error)
	ListRDS() ([]CloudResource, error)
	StartECS(instanceID string) (string, error)
	StopECS(instanceID string, stoppedMode string) (string, error)
	StartRDS(instanceID string) (string, error)
	StopRDS(instanceID string) (string, error)
}

type ProviderError struct {
	Message   string
	Code      string
	RequestID string
}

func (e *ProviderError) Error() string { return e.Message }

func asProviderError(err error) *ProviderError {
	if err == nil {
		return nil
	}
	if pe, ok := err.(*ProviderError); ok {
		return pe
	}
	return &ProviderError{Message: err.Error()}
}

func humanError(err error) string {
	pe := asProviderError(err)
	msg, code := pe.Message, pe.Code
	if strings.Contains(code, "InvalidSystemDiskCategory") || strings.Contains(msg, "NoStock") {
		return "库存不足，节省停机模式回收了计算资源，请稍后重试或改用普通停机"
	}
	if strings.Contains(code, "IncorrectInstanceStatus") || strings.Contains(code, "IncorrectDBInstanceState") {
		return "实例状态不满足操作条件，可能正在变更中，请稍后重试"
	}
	if strings.Contains(code, "Forbidden") || strings.Contains(code, "NoPermission") || strings.Contains(code, "Unauthorized") {
		return "云账号权限不足，请检查 RAM 子用户的 ECS/RDS 启停权限"
	}
	if strings.Contains(code, "InvalidAccessKeyId") || strings.Contains(code, "SignatureDoesNotMatch") {
		return "AK/SK 无效或已失效，请在「云账号」页面更新凭证"
	}
	if strings.Contains(code, "Throttling") {
		return "云 API 触发限流，请稍后重试"
	}
	if len(msg) > 500 {
		return msg[:500]
	}
	return msg
}

// ---------------------------------------------------------------------------
// 全局公有云 API 限流：固定 5 次/秒（最小间隔 200ms），覆盖所有 provider 与账号。
// ---------------------------------------------------------------------------

type cloudLimiter struct {
	mu   sync.Mutex
	next time.Time
}

func (l *cloudLimiter) acquire() {
	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	wait := l.next.Sub(now)
	l.next = l.next.Add(200 * time.Millisecond)
	l.mu.Unlock()
	if wait > 0 {
		time.Sleep(wait)
	}
}

var cloudCallLimiter = &cloudLimiter{}

func (s *Server) providerFor(a *CloudAccount) (Provider, error) {
	sk := s.crypt.decrypt(a.AccessKeySecretEnc)
	switch a.Provider {
	case "alibaba":
		return newAliyunProvider(a.AccessKeyID, sk, a.Region, jsonMap(a.VPCIDsJSON)), nil
	case "volcengine":
		return newVolcProvider(a.AccessKeyID, sk, a.Region, jsonMap(a.VPCIDsJSON)), nil
	default:
		return nil, fmt.Errorf("不支持的云厂商: %s", a.Provider)
	}
}

func (s *Server) listAllCloud(p Provider) ([]CloudResource, []string, error) {
	out := []CloudResource{}
	errs := []string{}
	for _, item := range []struct {
		label string
		fn    func() ([]CloudResource, error)
	}{
		{"ECS", p.ListECS}, {"RDS", p.ListRDS},
	} {
		rows, err := item.fn()
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", item.label, err))
			continue
		}
		out = append(out, rows...)
	}
	if len(errs) > 0 && len(out) == 0 {
		return nil, errs, &ProviderError{Message: strings.Join(errs, "; ")}
	}
	return out, errs, nil
}

func mibToGB(v any) int64 {
	var mib float64
	switch x := v.(type) {
	case float64:
		mib = x
	case int:
		mib = float64(x)
	case int64:
		mib = float64(x)
	case string:
		_, _ = fmt.Sscanf(x, "%f", &mib)
	default:
		return 0
	}
	if mib <= 0 {
		return 0
	}
	gb := int64(mib/1024 + 0.5)
	if gb < 1 {
		gb = 1
	}
	return gb
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case int:
		return int64(x)
	case int64:
		return x
	case jsonNumber:
		n, _ := x.Int64()
		return n
	case string:
		var n int64
		_, _ = fmt.Sscanf(x, "%d", &n)
		return n
	}
	return 0
}

// jsonNumber 仅为 toInt64 提供 json.Number 的抽象，避免额外导入。
type jsonNumber interface{ Int64() (int64, error) }

func normCharge(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "postpaid", "postpay", "post_paid", "按量计费":
		return "PostPaid"
	case "prepaid", "prepay", "pre_paid", "包年包月":
		return "PrePaid"
	}
	return raw
}

func normEnv(name string) string {
	low := strings.ToLower(name)
	for _, kw := range []string{"prod", "prd", "stg", "uat", "sit", "dev", "test", "qa"} {
		if strings.Contains(low, "-"+kw+"-") || strings.HasSuffix(low, "-"+kw) {
			return strings.ToUpper(kw)
		}
	}
	return ""
}

func firstString(vals ...any) string {
	for _, v := range vals {
		switch x := v.(type) {
		case string:
			if x != "" {
				return x
			}
		}
	}
	return ""
}
