package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

type volcProvider struct {
	ak, sk, region string
	vpcIDs         []string
	client         *http.Client
}

func newVolcProvider(ak, sk, region string, vpcIDs []string) Provider {
	return &volcProvider{ak: ak, sk: sk, region: region, vpcIDs: vpcIDs,
		client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *volcProvider) matchVPC(vpc string) bool {
	if len(p.vpcIDs) == 0 {
		return true
	}
	for _, id := range p.vpcIDs {
		if id == vpc {
			return true
		}
	}
	return false
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

func volcQuote(s string) string {
	q := url.QueryEscape(s)
	q = strings.ReplaceAll(q, "+", "%20")
	q = strings.ReplaceAll(q, "*", "%2A")
	q = strings.ReplaceAll(q, "%7E", "~")
	return q
}

func (p *volcProvider) call(service, action, version string, payload map[string]any) (map[string]any, error) {
	cloudCallLimiter.acquire()
	prefix := service
	if service == "rds_mysql" {
		prefix = "rds-mysql"
	}
	host := fmt.Sprintf("%s.%s.volcengineapi.com", prefix, p.region)
	body, _ := json.Marshal(payload)
	xDate := time.Now().UTC().Format("20060102T150405Z")
	bodyHash := fmt.Sprintf("%x", sha256.Sum256(body))

	headers := map[string]string{
		"Content-Type":     "application/json",
		"Host":             host,
		"X-Date":           xDate,
		"X-Content-Sha256": bodyHash,
	}
	signed := map[string]string{}
	for k, v := range headers {
		low := strings.ToLower(k)
		if low == "content-type" || low == "content-md5" || low == "host" || strings.HasPrefix(low, "x-") {
			signed[low] = v
		}
	}
	keys := make([]string, 0, len(signed))
	for k := range signed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	signedHeaders := strings.Join(keys, ";")
	var signedStr strings.Builder
	for _, k := range keys {
		signedStr.WriteString(k + ":" + signed[k] + "\n")
	}
	canonicalQuery := "Action=" + volcQuote(action) + "&Version=" + volcQuote(version)
	canonicalRequest := strings.Join([]string{
		"POST", "/", canonicalQuery, signedStr.String(), signedHeaders, bodyHash,
	}, "\n")
	scope := strings.Join([]string{xDate[:8], p.region, service, "request"}, "/")
	canonicalHash := fmt.Sprintf("%x", sha256.Sum256([]byte(canonicalRequest)))
	stringToSign := strings.Join([]string{"HMAC-SHA256", xDate, scope, canonicalHash}, "\n")
	key := hmacSHA256([]byte(p.sk), xDate[:8])
	key = hmacSHA256(key, p.region)
	key = hmacSHA256(key, service)
	key = hmacSHA256(key, "request")
	signature := hex.EncodeToString(hmacSHA256(key, stringToSign))
	headers["Authorization"] = fmt.Sprintf(
		"HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s", p.ak, scope, signedHeaders, signature)

	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("https://%s/?Action=%s&Version=%s", host, action, version), strings.NewReader(string(body)))
	if err != nil {
		return nil, &ProviderError{Message: "构造请求失败: " + err.Error()}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, &ProviderError{Message: "网络请求失败: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, &ProviderError{Message: fmt.Sprintf("响应非 JSON（HTTP %d）: %s", resp.StatusCode, truncate(string(raw), 200))}
	}
	meta := asMap(data["ResponseMetadata"])
	if errObj := asMap(meta["Error"]); len(errObj) > 0 {
		msg := firstString(asStr(errObj["Message"]), asStr(errObj["MessageCN"]), "未知错误")
		return nil, &ProviderError{Message: msg, Code: asStr(errObj["Code"]), RequestID: asStr(meta["RequestId"])}
	}
	if resp.StatusCode >= 400 {
		return nil, &ProviderError{Message: fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncate(string(raw), 200))}
	}
	return asMap(data["Result"]), nil
}

func (p *volcProvider) TestConnection() (bool, string) {
	result, err := p.call("ecs", "DescribeInstances", "2020-04-01",
		map[string]any{"RegionId": p.region, "MaxResults": 1})
	if err != nil {
		return false, err.Error()
	}
	return true, fmt.Sprintf("连接正常（%s 可见 ECS %v 台）", p.region, result["TotalCount"])
}

func (p *volcProvider) ListECS() ([]CloudResource, error) {
	out := []CloudResource{}
	payload := map[string]any{"RegionId": p.region, "MaxResults": 100}
	for {
		result, err := p.call("ecs", "DescribeInstances", "2020-04-01", payload)
		if err != nil {
			return nil, err
		}
		items := asSlice(result["Instances"])
		for _, raw := range items {
			it := asMap(raw)
			vpc := asStr(it["VpcId"])
			if !p.matchVPC(vpc) {
				continue
			}
			ip := ""
			for _, nic := range asSlice(it["NetworkInterfaces"]) {
				ip = asStr(asMap(nic)["PrimaryIpAddress"])
				if ip != "" {
					break
				}
			}
			if ip == "" {
				ip = firstString(asStr(it["PrimaryIpAddress"]), asStr(it["PrivateIpAddress"]))
			}
			spec := firstString(asStr(it["InstanceTypeId"]), asStr(it["InstanceType"]))
			out = append(out, CloudResource{
				ResourceID: asStr(it["InstanceId"]),
				ResourceName: firstString(asStr(it["InstanceName"]), asStr(it["InstanceId"])),
				ResourceType: "ECS",
				Status:       strings.ToLower(firstString(asStr(it["Status"]), "unknown")),
				Region:       p.region,
				Zone:         asStr(it["ZoneId"]),
				Spec:         spec,
				CPU:          nullInt(toInt64(firstNonNil(it["Cpus"], it["Cpu"]))),
				MemoryGB:     nullInt(mibToGB(it["MemorySize"])),
				ChargeType:   normCharge(asStr(it["InstanceChargeType"])),
				PrivateIP:    ip,
				VPCID:        vpc,
				Tags:         map[string]any{},
			})
		}
		token := asStr(result["NextToken"])
		if token == "" || len(items) == 0 {
			break
		}
		payload = map[string]any{"RegionId": p.region, "MaxResults": 100, "NextToken": token}
	}
	return out, nil
}

func firstNonNil(vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return nil
}

var nodeSpecRE = regexp.MustCompile(`(\d+)c(\d+)g(?:\.|$)`)

func volcRDSpecs(db map[string]any) (int64, int64) {
	spec := asStr(db["NodeSpec"])
	if m := nodeSpecRE.FindStringSubmatch(strings.ToLower(spec)); len(m) >= 3 {
		var cpu, mem int64
		_, _ = fmt.Sscanf(m[1], "%d", &cpu)
		_, _ = fmt.Sscanf(m[2], "%d", &mem)
		return cpu, mem
	}
	cpu := toInt64(firstNonNil(db["VCpu"], db["Vcpu"], db["Cpu"]))
	mem := toInt64(firstNonNil(db["Memory"], db["MemorySize"]))
	if mem >= 1024 {
		mem = (mem + 512) / 1024
	}
	return cpu, mem
}

func volcEndpoint(db map[string]any) string {
	eps := asSlice(firstNonNil(db["AddressObject"], db["Endpoints"]))
	for _, raw := range eps {
		ep := asMap(raw)
		if strings.ToLower(asStr(ep["NetworkType"])) == "private" || strings.ToLower(asStr(ep["NetworkType"])) == "inner" {
			return firstString(asStr(ep["Domain"]), asStr(ep["IPAddress"]), asStr(ep["Address"]))
		}
	}
	for _, raw := range eps {
		ep := asMap(raw)
		if v := firstString(asStr(ep["Domain"]), asStr(ep["IPAddress"]), asStr(ep["Address"])); v != "" {
			return v
		}
	}
	return firstString(asStr(db["ConnectionString"]), asStr(db["Endpoint"]))
}

func parseEngineVersion(raw string) (string, string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	parts := strings.SplitN(raw, "_", 2)
	if len(parts) < 2 {
		parts = strings.SplitN(raw, " ", 2)
	}
	if len(parts) < 2 {
		return raw, ""
	}
	return parts[0], strings.ReplaceAll(parts[1], "_", ".")
}

func (p *volcProvider) ListRDS() ([]CloudResource, error) {
	out := []CloudResource{}
	page := 1
	for {
		result, err := p.call("rds_mysql", "DescribeDBInstances", "2022-01-01",
			map[string]any{"RegionId": p.region, "PageSize": 100, "PageNumber": page})
		if err != nil {
			return nil, err
		}
		items := asSlice(result["Instances"])
		for _, raw := range items {
			db := asMap(raw)
			vpc := asStr(db["VpcId"])
			if !p.matchVPC(vpc) {
				continue
			}
			engine, ver := parseEngineVersion(asStr(db["DBEngineVersion"]))
			cpu, mem := volcRDSpecs(db)
			charge := asStr(asMap(db["ChargeDetail"])["ChargeType"])
			if charge == "" {
				charge = asStr(db["ChargeType"])
			}
			out = append(out, CloudResource{
				ResourceID: asStr(db["InstanceId"]),
				ResourceName: firstString(asStr(db["InstanceName"]), asStr(db["InstanceId"])),
				ResourceType: "RDS",
				Status:       strings.ToLower(firstString(asStr(db["InstanceStatus"]), "unknown")),
				Region:       p.region,
				Zone:         firstString(asStr(db["ZoneId"]), asStr(db["Zone"])),
				Spec:         firstString(asStr(db["NodeSpec"]), asStr(db["DBInstanceClass"])),
				EngineVersion: strings.TrimSpace(engine + " " + ver),
				CPU:          nullInt(cpu),
				MemoryGB:     nullInt(mem),
				ChargeType:   normCharge(charge),
				PrivateIP:    volcEndpoint(db),
				VPCID:        vpc,
				Tags:         map[string]any{},
			})
		}
		if len(items) < 100 {
			break
		}
		page++
	}
	return out, nil
}

func (p *volcProvider) StartECS(id string) (string, error) {
	r, err := p.call("ecs", "StartInstance", "2020-04-01", map[string]any{"InstanceId": id})
	if err != nil {
		return "", err
	}
	return firstString(asStr(r["RequestId"]), asStr(asMap(r["ResponseMetadata"])["RequestId"])), nil
}

func (p *volcProvider) StopECS(id, mode string) (string, error) {
	r, err := p.call("ecs", "StopInstance", "2020-04-01",
		map[string]any{"InstanceId": id, "StoppedMode": mode})
	if err != nil {
		return "", err
	}
	return firstString(asStr(r["RequestId"]), asStr(asMap(r["ResponseMetadata"])["RequestId"])), nil
}

func (p *volcProvider) StartRDS(id string) (string, error) {
	r, err := p.call("rds_mysql", "StartDBInstance", "2022-01-01", map[string]any{"InstanceId": id})
	if err != nil {
		return "", err
	}
	return firstString(asStr(r["RequestId"]), asStr(asMap(r["ResponseMetadata"])["RequestId"])), nil
}

func (p *volcProvider) StopRDS(id string) (string, error) {
	r, err := p.call("rds_mysql", "StopDBInstance", "2022-01-01", map[string]any{"InstanceId": id})
	if err != nil {
		return "", err
	}
	return firstString(asStr(r["RequestId"]), asStr(asMap(r["ResponseMetadata"])["RequestId"])), nil
}
