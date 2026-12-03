package server

import (
	"fmt"
	"strings"
)

func getOrCreateApp(s *Server, code, name string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM applications WHERE code=?`, code).Scan(&id)
	if err == nil {
		// 应用被停用后同步不应自动启用；保留历史状态。
		return id, nil
	}
	res, err := s.db.Exec(`INSERT INTO applications(name,code,owner,remark,enabled,created_at) VALUES(?,?,?,?,1,?)`,
		name, code, "", "", dbNow())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func calcStopSaving(charge string) (any, string) {
	switch charge {
	case "PostPaid":
		return 1, "按量付费，停机可省计算/规格费"
	case "PrePaid":
		return 0, "包年包月，停机期间费用照收"
	}
	return nil, "计费类型未知"
}

type syncStat struct {
	Account string `json:"account"`
	Added   int    `json:"added"`
	Updated int    `json:"updated"`
	Removed int    `json:"removed"`
	Total   int    `json:"total"`
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

func (s *Server) syncAccount(a *CloudAccount) syncStat {
	stat := syncStat{Account: a.Name, OK: true}
	p, err := s.providerFor(a)
	if err != nil {
		stat.OK, stat.Message = false, err.Error()
		s.markAccountSync(a, "失败："+err.Error())
		return stat
	}
	cloud, typeErrors, err := s.listAllCloud(p)
	if err != nil {
		stat.OK, stat.Message = false, err.Error()
		s.markAccountSync(a, "失败："+err.Error())
		return stat
	}

	seen := map[string]bool{}
	for _, cr := range cloud {
		if cr.ResourceID == "" {
			continue
		}
		seen[cr.ResourceID] = true
		parsed := parseResourceName(cr.ResourceName)
		appID, err := getOrCreateApp(s, parsed.AppCode, parsed.AppName)
		if err != nil {
			continue
		}
		saving, reason := calcStopSaving(cr.ChargeType)
		var existingID int64
		var manualID, autoID, effectiveID int64
		err = s.db.QueryRow(`SELECT id,manual_app_id,auto_app_id,effective_app_id FROM resources WHERE account_id=? AND resource_id=?`,
			a.ID, cr.ResourceID).Scan(&existingID, &manualID, &autoID, &effectiveID)
		if err == nil {
			stat.Updated++
			eff := autoID
			if manualID != 0 {
				eff = manualID
			}
			_, err = s.db.Exec(`UPDATE resources SET resource_name=?,resource_type=?,provider=?,region=?,zone=?,status=?,env=?,spec=?,engine_version=?,cpu=?,memory_gb=?,charge_type=?,private_ip=?,vpc_id=?,tags=?,stop_saving=?,stop_saving_reason=?,deleted_on_cloud=0,released_at=NULL,last_sync_at=?,auto_app_id=?,effective_app_id=? WHERE id=?`,
				cr.ResourceName, cr.ResourceType, a.Provider, firstString(cr.Region, a.Region), cr.Zone,
				cr.Status, parsed.Env, cr.Spec, cr.EngineVersion, nullable(cr.CPU.Int64), nullable(cr.MemoryGB.Int64),
				cr.ChargeType, cr.PrivateIP, cr.VPCID, marshalJSON(map[string]any{}), saving, reason,
				dbNow(), appID, eff, existingID)
		} else {
			stat.Added++
			_, err = s.db.Exec(`INSERT INTO resources(account_id,auto_app_id,manual_app_id,effective_app_id,resource_id,resource_name,resource_type,provider,region,zone,status,env,spec,engine_version,cpu,memory_gb,charge_type,private_ip,vpc_id,tags,stop_saving,stop_saving_reason,managed,deleted_on_cloud,last_sync_at,created_at) VALUES(?,?,NULL,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,0,?,?)`,
				a.ID, appID, appID, cr.ResourceID, cr.ResourceName, cr.ResourceType, a.Provider,
				firstString(cr.Region, a.Region), cr.Zone, cr.Status, parsed.Env, cr.Spec, cr.EngineVersion,
				nullable(cr.CPU.Int64), nullable(cr.MemoryGB.Int64), cr.ChargeType, cr.PrivateIP, cr.VPCID,
				marshalJSON(map[string]any{}), saving, reason, dbNow(), dbNow())
		}
		if err != nil {
			stat.Message = fmt.Sprintf("写入资源失败：%v", err)
		}
	}

	if len(seen) > 0 {
		rows, err := s.db.Query(`SELECT id,resource_id FROM resources WHERE account_id=? AND managed=1 AND deleted_on_cloud=0`, a.ID)
		if err == nil {
			type pair struct{ id int64; rid string }
			toRemove := []pair{}
			for rows.Next() {
				var v pair
				if rows.Scan(&v.id, &v.rid) == nil && !seen[v.rid] {
					toRemove = append(toRemove, v)
				}
			}
			rows.Close()
			for _, v := range toRemove {
				if _, err := s.db.Exec(`UPDATE resources SET deleted_on_cloud=1,released_at=?,last_sync_at=? WHERE id=?`,
					dbNow(), dbNow(), v.id); err == nil {
					stat.Removed++
				}
			}
		}
	}
	stat.Total = len(seen)

	msg := fmt.Sprintf("成功：新增 %d，更新 %d，云上已释放 %d，共 %d 个",
		stat.Added, stat.Updated, stat.Removed, stat.Total)
	if len(typeErrors) > 0 {
		stat.Message = "部分类型失败：" + strings.Join(typeErrors, "；")
		msg = fmt.Sprintf("部分成功：新增 %d，更新 %d，云上已释放 %d，共 %d 个；以下类型同步失败：%s",
			stat.Added, stat.Updated, stat.Removed, stat.Total, strings.Join(typeErrors, "；"))
	}
	s.markAccountSync(a, msg)
	return stat
}

func (s *Server) markAccountSync(a *CloudAccount, msg string) {
	_, _ = s.db.Exec(`UPDATE cloud_accounts SET last_sync_at=?,last_sync_msg=? WHERE id=?`, dbNow(), msg, a.ID)
}

func (s *Server) syncAll() []syncStat {
	rows, err := s.db.Query(`SELECT ` + accountCols + ` FROM cloud_accounts WHERE enabled=1 ORDER BY id`)
	if err != nil {
		return []syncStat{}
	}
	accounts := []*CloudAccount{}
	for rows.Next() {
		a, err := scanAccount(rows)
		if err == nil {
			accounts = append(accounts, a)
		}
	}
	rows.Close()
	out := []syncStat{}
	for _, a := range accounts {
		out = append(out, s.syncAccount(a))
	}
	return out
}

func (s *Server) recomputeAppBinding() (int, int) {
	rows, err := s.db.Query(`SELECT ` + resourceCols + ` FROM resources`)
	if err != nil {
		return 0, 0
	}
	resources := []*Resource{}
	for rows.Next() {
		r, err := scanResource(rows)
		if err == nil {
			resources = append(resources, r)
		}
	}
	rows.Close()
	changed := 0
	for _, r := range resources {
		parsed := parseResourceName(r.ResourceName)
		appID, err := getOrCreateApp(s, parsed.AppCode, parsed.AppName)
		if err != nil {
			continue
		}
		if !r.AutoAppID.Valid || r.AutoAppID.Int64 != appID {
			changed++
		}
		eff := appID
		if r.ManualAppID.Valid && r.ManualAppID.Int64 != 0 {
			eff = r.ManualAppID.Int64
		}
		_, _ = s.db.Exec(`UPDATE resources SET auto_app_id=?,effective_app_id=?,env=? WHERE id=?`,
			appID, eff, parsed.Env, r.ID)
	}
	return len(resources), changed
}
