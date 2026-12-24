// 侧栏：服务按功能分组。有专属页面的用原来的名字和图标，其余进通用页面 /s/<id>。
package main

import (
	"slices"
	"strings"
)

type navLink struct {
	ID, Tab, Href, Icon, Name string
	Own, On                   bool // 有专属页面；当前页
}

type navArea struct {
	Name  string
	Links []navLink
}

// 一组超过 8 个就先收起后面的，异常的和当前页照样显示
func (a navArea) Rest() int { return len(a.Links) - 8 }

// 大组的顺序；没列在里面的（接入时自定的分组）排在后面，「其他」最后
var areas = []string{"网络", "AI", "影视", "设备", "容器", "任务"} // i18n:ok

var topNav = []navLink{{Tab: "home", Href: "/", Icon: "layout", Name: "概览"}, {Tab: "hw", Href: "/hw", Icon: "gauge", Name: "硬件"}, {Tab: "connect", Href: "/connect", Icon: "plug", Name: "接入"}, {Tab: "settings", Href: "/settings", Icon: "gear", Name: "设置"}} // i18n:ok

// 专属页面：地址 → 标签、图标、名字
var ownTabs = map[string]navLink{"/mlx": {Tab: "mlx", Icon: "cpu", Name: "本地模型"}} // i18n:ok

// 旧说法和英文名照样认，存的都是中文原名
var groupAliases = map[string]string{"nas": "设备", "network": "网络", "ai": "AI", "media": "影视", "devices": "设备", "containers": "容器", "jobs": "任务", "other": "其他"} // i18n:ok

func groupAlias(g string) string {
	if v := groupAliases[strings.ToLower(g)]; v != "" {
		return v
	}
	return g
}

var areaFix = map[string]string{} // 侧栏里另归一组的服务

func areaOf(it Item) string {
	if a := areaFix[it.ID]; a != "" {
		return a
	}
	return it.Group
}

func areaRank(g string) int {
	if i := slices.Index(areas, g); i >= 0 {
		return i
	}
	if g == "其他" { // i18n:ok
		return 1000
	}
	return 100
}

// 同一个软件的几个服务合成一页，侧栏和列表里只占一行；检查、告警、重启仍各管各的
type family struct {
	Name string
	Kids []string
}

var families = map[string]family{}

// 并进了哪个服务的页面；自己就是主的或没合并的返回空
func parentOf(id string) string {
	for p, f := range families {
		if slices.Contains(f.Kids, id) {
			return p
		}
	}
	return ""
}

func navAreas(tab string, cur *Item) []navArea {
	out, idx := []navArea{}, map[string]int{}
	if cur != nil && parentOf(cur.ID) != "" {
		cur = itemByID(parentOf(cur.ID))
	}
	for _, it := range allItems() {
		if parentOf(it.ID) != "" {
			continue
		}
		l := navLink{ID: it.ID, Tab: "svc", Href: homePage(it), Icon: iconOf(it), Name: shortName(it)}
		if f, ok := families[it.ID]; ok {
			l.Name = f.Name
		}
		if o, ok := ownTabs[ownPage(it)]; ok {
			l.Tab, l.Icon, l.Name, l.Own = o.Tab, o.Icon, tr(o.Name), true
			l.On = tab == o.Tab
		}
		if tab == "svc" && cur != nil && cur.ID == it.ID {
			l.On = true
		}
		if l.Icon == "" {
			l.Icon = "layout"
			if areaOf(it) == "任务" { // i18n:ok
				l.Icon = "clock"
			}
		}
		g := areaOf(it)
		i, ok := idx[g]
		if !ok {
			i = len(out)
			idx[g] = i
			out = append(out, navArea{Name: g})
		}
		out[i].Links = append(out[i].Links, l)
	}
	for _, a := range out { // 有专属页面的排前面
		slices.SortStableFunc(a.Links, func(x, y navLink) int {
			if x.Own == y.Own {
				return 0
			} else if x.Own {
				return -1
			}
			return 1
		})
	}
	slices.SortStableFunc(out, func(a, b navArea) int { return areaRank(a.Name) - areaRank(b.Name) })
	return out
}
