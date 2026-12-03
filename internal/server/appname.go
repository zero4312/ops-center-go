package server

import (
	"regexp"
	"strings"
)

const (
	unclassified      = "未分类"
	unclassifiedCode  = "__unclassified__"
)

var namePattern = regexp.MustCompile(`(?i)^(APC|APHK|APSH|AP)[-_](.+)[-_](PROD|PRD|STG|UAT|SIT|DEV|TEST|QA)(?:[-_](.*))?$`)

type parsedName struct {
	AppCode string `json:"app_code"`
	AppName string `json:"app_name"`
	Env     string `json:"env"`
	Role    string `json:"role"`
	Matched bool   `json:"matched"`
}

func parseResourceName(name string) parsedName {
	raw := strings.TrimSpace(name)
	if raw == "" {
		return parsedName{AppCode: unclassifiedCode, AppName: unclassified}
	}
	m := namePattern.FindStringSubmatch(raw)
	if m == nil || strings.TrimSpace(m[2]) == "" {
		return parsedName{AppCode: unclassifiedCode, AppName: unclassified}
	}
	prefix := strings.ToUpper(m[1])
	appPart := strings.TrimSpace(m[2])
	env := strings.ToUpper(m[3])
	rest := strings.TrimSpace(m[4])
	role := ""
	if rest != "" {
		role = strings.TrimSpace(strings.Split(rest, "-")[0])
	}
	code := prefix + "-" + appPart
	return parsedName{AppCode: code, AppName: code, Env: env, Role: role, Matched: true}
}
