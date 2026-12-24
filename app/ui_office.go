// 首页的像素办公室：一层 4 个房间，一个房间对应一个服务分组。
// 工位数固定，异常的服务优先上座；坐不下的计入房间牌，点房间牌看全员。分组超过 4 个自动往上加楼层。
// 坐标是 2560×1440 原图上人物脚底中点和宽度。新增服务不用改这里；想给它固定工位和专属人物再在 cast 里加一条。
package main

import "fmt"

type spot struct {
	X, Y, W int
	Mirror  bool
}

type roomDef struct {
	Group        string   // 一层这个房间默认属于哪个分组
	SignX, SignY int      // 房间牌位置
	Spots        []spot   // 工位
	Pool         []string // 没有专属人物的服务从这里挑
}

var rooms = [4]roomDef{
	{"网络", 800, 350, []spot{{690, 600, 145, false}, {855, 520, 140, false}, {1050, 440, 120, false}, {985, 615, 95, false}, {1170, 545, 108, false}}, // i18n:ok
		[]string{"courier", "analyst", "operator", "gatekeeper", "pilot"}},
	{"AI", 1900, 340, []spot{{1360, 565, 140, false}, {1405, 745, 155, false}, {1800, 565, 150, false}, {1625, 700, 140, false}, {1860, 810, 150, false}, {2075, 720, 130, true}, {1640, 505, 80, false}, {1980, 615, 100, true}},
		[]string{"bot-chat", "receptionist", "bot-brain", "bot-eye", "typist"}},
	{"影视", 485, 620, []spot{{625, 830, 145, false}, {905, 930, 155, false}, {470, 745, 120, false}, {1140, 850, 115, true}}, // i18n:ok
		[]string{"librarian", "detective", "analyst", "receptionist"}},
	{"设备", 1580, 845, []spot{{1840, 1015, 150, false}, {1400, 1085, 112, true}, {1625, 1140, 150, true}, {2040, 935, 105, false}}, // i18n:ok
		[]string{"cameraman", "operator", "analyst", "typist"}},
}

// 专属人物和固定工位
type actor struct {
	Short, Sprite string
	Spot          int
}

var cast = map[string]actor{}

var robots = map[string]bool{"bot-chat": true, "bot-brain": true, "bot-eye": true} // 机器人造型的图

// 背景图是原图裁出来的这一块
const cropX, cropY, cropW, cropH = 270, 130, 2000, 1220

type SeatView struct {
	ID     string  `json:"id"`
	Img    string  `json:"img"`
	Down   string  `json:"down"`
	Mirror bool    `json:"mirror"`
	Left   float64 `json:"l"`
	Top    float64 `json:"t"`
	Width  float64 `json:"w"`
	Z      int     `json:"z"`
}

type RoomView struct {
	Group string     `json:"group"`
	Left  float64    `json:"l"`
	Top   float64    `json:"t"`
	Seats []SeatView `json:"seats"`
	More  int        `json:"more"` // 坐不下的人数
}

type Floor struct {
	Rooms []RoomView `json:"rooms"`
}

func shortName(it Item) string {
	if a, ok := cast[it.ID]; ok {
		return a.Short
	}
	return it.Name
}

func pctX(v int) float64 { return float64((v-cropX)*10000/cropW) / 100 }
func pctY(v int) float64 { return float64((v-cropY)*10000/cropH) / 100 }

func hashOf(s string) int {
	h := 0
	for _, c := range s {
		h = (h*31 + int(c)) & 0x7fffffff
	}
	return h
}

// 分组 → (楼层, 房间)。四个主题分组固定在一层，其余按出现顺序填空房间，满了加楼层。
func placeGroups(groups []string) map[string][2]int {
	at, used := map[string][2]int{}, map[[2]int]bool{}
	for _, g := range groups {
		for i, r := range rooms {
			if r.Group == g {
				at[g], used[[2]int{0, i}] = [2]int{0, i}, true
			}
		}
	}
	n := 0
	for _, g := range groups {
		if _, ok := at[g]; ok {
			continue
		}
		for used[[2]int{n / 4, n % 4}] {
			n++
		}
		p := [2]int{n / 4, n % 4}
		at[g], used[p] = p, true
	}
	return at
}

// 选谁上座：异常 > 不稳定 > 其他；有固定工位的尽量坐回原位。status 为空表示还不知道。
func seatRoom(def roomDef, members []Item, status map[string]string) ([]SeatView, int) {
	n := len(def.Spots)
	chosen := map[string]bool{}
	rank := map[string]int{"bad": 0, "warn": 1}
	for want := 0; want <= 2; want++ {
		for _, it := range members {
			r, ok := rank[status[it.ID]]
			if !ok {
				r = 2
			}
			if len(chosen) < n && r == want {
				chosen[it.ID] = true
			}
		}
	}
	taken, at := make([]bool, n), map[string]int{}
	for _, it := range members {
		if a, ok := cast[it.ID]; ok && chosen[it.ID] && a.Spot < n && !taken[a.Spot] && def.Spots != nil {
			at[it.ID], taken[a.Spot] = a.Spot, true
		}
	}
	free := 0
	for _, it := range members {
		if _, ok := at[it.ID]; ok || !chosen[it.ID] {
			continue
		}
		for taken[free] {
			free++
		}
		at[it.ID], taken[free] = free, true
	}
	var out []SeatView
	for _, it := range members {
		i, ok := at[it.ID]
		if !ok {
			continue
		}
		p, sprite := def.Spots[i], spriteOf(def, it)
		down := "down_human"
		if robots[sprite] {
			down = "down_robot"
		}
		out = append(out, SeatView{ID: it.ID, Img: asset("img/" + sprite + ".webp"), Down: asset("img/" + down + ".webp"),
			Mirror: p.Mirror, Left: pctX(p.X), Top: pctY(p.Y), Width: float64(p.W*10000/cropW) / 100, Z: p.Y})
	}
	return out, len(members) - len(out)
}

func spriteOf(def roomDef, it Item) string {
	if a, ok := cast[it.ID]; ok {
		return a.Sprite
	}
	return def.Pool[hashOf(it.ID)%len(def.Pool)]
}

func officeLayout(list []Item, status map[string]string) []Floor {
	var groups []string
	by := map[string][]Item{}
	for _, it := range list {
		if by[it.Group] == nil {
			groups = append(groups, it.Group)
		}
		by[it.Group] = append(by[it.Group], it)
	}
	at := placeGroups(groups)
	floors := 1
	for _, p := range at {
		floors = max(floors, p[0]+1)
	}
	out := make([]Floor, floors)
	grid := make([][4]*RoomView, floors)
	for _, g := range groups {
		p := at[g]
		def := rooms[p[1]]
		seats, more := seatRoom(def, by[g], status)
		grid[p[0]][p[1]] = &RoomView{Group: g, Left: pctX(def.SignX), Top: pctY(def.SignY), Seats: seats, More: more}
	}
	for f := range grid {
		out[f].Rooms = []RoomView{}
		for _, r := range grid[f] {
			if r != nil {
				out[f].Rooms = append(out[f].Rooms, *r)
			}
		}
	}
	return out
}

// 房间视图里每个服务用的小头像
func avatarOf(it Item, room int) string {
	return asset(fmt.Sprintf("img/%s.webp", spriteOf(rooms[room], it)))
}
