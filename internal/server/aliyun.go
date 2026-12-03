package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type aliyunProvider struct {
	ak, sk, region string
	vpcIDs         []string
	client         *http.Client
}

func newAliyunProvider(ak, sk, region string, vpcIDs []string) Provider {
	return &aliyunProvider{ak: ak, sk: sk, region: region, vpcIDs: vpcIDs,
		client: &http.Client{Timeout: 30 * time.Second}}
}

func (p *aliyunProvider) matchVPC(vpc string) bool {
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

func aliyunEncode(s string) string {
	q := url.QueryEscape(s)
	q = strings.ReplaceAll(q, "+", "%20")
	q = strings.ReplaceAll(q, "*", "%2A")
	q = strings.ReplaceAll(q, "%7E", "~")
	return q
}

func (p *aliyunProvider) do(service, action, version string, params map[string]any) (map[string]any, error) {
	cloudCallLimiter.acquire()
	q := map[string]string{
		"Action":           action,
		"Version":          version,
		"Format":           "JSON",
		"AccessKeyId":      p.ak,
		"SignatureNonce":   randomToken(8),
		"SignatureVersion": "1.0",
		"SignatureMethod":  "HMAC-SHA1",
		"Timestamp":        time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		"RegionId":         p.region,
	}
	for k, v := range params {
		switch x := v.(type) {
		case string:
			q[k] = x
		case int:
			q[k] = strconv.Itoa(x)
		case bool:
			q[k] = strconv.FormatBool(x)
		default:
			b, _ := json.Marshal(v)
			q[k] = string(b)
		}
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, 0, len(keys))
	for _, k := range keys {
		pairs = append(pairs, aliyunEncode(k)+"="+aliyunEncode(q[k]))
	}
	toSign := "POST&%2F&" + aliyunEncode(strings.Join(pairs, "&"))
	mac := hmac.New(sha1.New, []byte(p.sk+"&"))
	mac.Write([]byte(toSign))
	q["Signature"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))

	form := url.Values{}
	for k, v := range q {
		form.Set(k, v)
	}
	host := "ecs.aliyuncs.com"
	if service == "rds" {
		host = "rds.aliyuncs.com"
	}
	req, err := http.NewRequest(http.MethodPost, "https://"+host+"/", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &ProviderError{Message: "构造请求失败: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, &ProviderError{Message: "网络请求失败: " + err.Error()}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, &ProviderError{Message: fmt.Sprintf("响应非 JSON（HTTP %d）: %s", resp.StatusCode, truncate(string(body), 200))}
	}
	if code, ok := data["Code"].(string); ok && code != "" {
		msg, _ := data["Message"].(string)
		rid, _ := data["RequestId"].(string)
		return nil, &ProviderError{Message: msg, Code: code, RequestID: rid}
	}
	return data, nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

func asSlice(v any) []any {
	if s, ok := v.([]any); ok {
		return s
	}
	return nil
}

func asStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func (p *aliyunProvider) TestConnection() (bool, string) {
	data, err := p.do("ecs", "DescribeInstances", "2014-05-26", map[string]any{"PageSize": 1, "PageNumber": 1})
	if err != nil {
		return false, err.Error()
	}
	total := toInt64(data["TotalCount"])
	return true, fmt.Sprintf("连接正常（%s 可见 ECS %d 台）", p.region, total)
}

func (p *aliyunProvider) ListECS() ([]CloudResource, error) {
	out := []CloudResource{}
	page := 1
	for {
		data, err := p.do("ecs", "DescribeInstances", "2014-05-26",
			map[string]any{"PageSize": 100, "PageNumber": page})
		if err != nil {
			return nil, err
		}
		items := asSlice(asMap(data["Instances"])["Instance"])
		for _, raw := range items {
			it := asMap(raw)
			vpc := firstString(asStr(asMap(it["VpcAttributes"])["VpcId"]), asStr(it["VpcId"]))
			if !p.matchVPC(vpc) {
				continue
			}
			ips := asSlice(asMap(asMap(it["VpcAttributes"])["PrivateIpAddress"])["IpAddress"])
			ip := ""
			if len(ips) > 0 {
				ip = asStr(ips[0])
			}
			if ip == "" {
				for _, nic := range asSlice(asMap(it["NetworkInterfaces"])["NetworkInterface"]) {
					ip = asStr(asMap(nic)["PrimaryIpAddress"])
					if ip != "" {
						break
					}
				}
			}
			if ip == "" {
				ip = asStr(it["InnerIpAddress"])
			}
			cpu := toInt64(it["Cpu"])
			out = append(out, CloudResource{
				ResourceID: asStr(it["InstanceId"]),
				ResourceName: firstString(asStr(it["InstanceName"]), asStr(it["InstanceId"])),
				ResourceType: "ECS",
				Status:       strings.ToLower(firstString(asStr(it["Status"]), "unknown")),
				Region:       p.region,
				Zone:         asStr(it["ZoneId"]),
				Spec:         asStr(it["InstanceType"]),
				CPU:          nullInt(cpu),
				MemoryGB:     nullInt(mibToGB(it["Memory"])),
				ChargeType:   normCharge(asStr(it["InstanceChargeType"])),
				PrivateIP:    ip,
				VPCID:        vpc,
				Tags:         map[string]any{},
			})
		}
		total := toInt64(data["TotalCount"])
		if len(items) < 100 || int64(page*100) >= total {
			break
		}
		page++
	}
	return out, nil
}

func (p *aliyunProvider) ListRDS() ([]CloudResource, error) {
	out := []CloudResource{}
	page := 1
	for {
		data, err := p.do("rds", "DescribeDBInstances", "2014-08-15",
			map[string]any{"PageSize": 100, "PageNumber": page})
		if err != nil {
			return nil, err
		}
		items := asSlice(asMap(data["Items"])["DBInstance"])
		for _, raw := range items {
			db := asMap(raw)
			vpc := asStr(db["VpcId"])
			if !p.matchVPC(vpc) {
				continue
			}
			out = append(out, CloudResource{
				ResourceID: asStr(db["DBInstanceId"]),
				ResourceName: firstString(asStr(db["DBInstanceDescription"]), asStr(db["DBInstanceId"])),
				ResourceType: "RDS",
				Status:       strings.ToLower(firstString(asStr(db["DBInstanceStatus"]), "unknown")),
				Region:       p.region,
				Zone:         asStr(db["ZoneId"]),
				Spec:         asStr(db["DBInstanceClass"]),
				EngineVersion: strings.TrimSpace(asStr(db["Engine"]) + " " + asStr(db["EngineVersion"])),
				MemoryGB:     nullInt(mibToGB(db["DBInstanceMemory"])),
				ChargeType:   normCharge(asStr(db["PayType"])),
				PrivateIP:    asStr(db["ConnectionString"]),
				VPCID:        vpc,
				Tags:         map[string]any{},
			})
		}
		total := toInt64(data["TotalRecordCount"])
		if len(items) < 100 || int64(page*100) >= total {
			break
		}
		page++
	}
	return out, nil
}

func (p *aliyunProvider) StartECS(id string) (string, error) {
	data, err := p.do("ecs", "StartInstances", "2014-05-26",
		map[string]any{"InstanceIds": []string{id}})
	if err != nil {
		return "", err
	}
	for _, raw := range asSlice(asMap(data["InstanceResponses"])["InstanceResponse"]) {
		it := asMap(raw)
		if asStr(it["InstanceId"]) == id && asStr(it["RequestId"]) != "" {
			return asStr(it["RequestId"]), nil
		}
	}
	return asStr(data["RequestId"]), nil
}

func (p *aliyunProvider) StopECS(id, mode string) (string, error) {
	data, err := p.do("ecs", "StopInstances", "2014-05-26",
		map[string]any{"InstanceIds": []string{id}, "StoppedMode": mode})
	if err != nil {
		return "", err
	}
	for _, raw := range asSlice(asMap(data["InstanceResponses"])["InstanceResponse"]) {
		it := asMap(raw)
		if asStr(it["InstanceId"]) == id && asStr(it["RequestId"]) != "" {
			return asStr(it["RequestId"]), nil
		}
	}
	return asStr(data["RequestId"]), nil
}

func (p *aliyunProvider) StartRDS(id string) (string, error) {
	data, err := p.do("rds", "StartDBInstance", "2014-08-15", map[string]any{"DBInstanceId": id})
	if err != nil {
		return "", err
	}
	return asStr(data["RequestId"]), nil
}

func (p *aliyunProvider) StopRDS(id string) (string, error) {
	data, err := p.do("rds", "StopDBInstance", "2014-08-15", map[string]any{"DBInstanceId": id})
	if err != nil {
		return "", err
	}
	return asStr(data["RequestId"]), nil
}
