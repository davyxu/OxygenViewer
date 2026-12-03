package server

import "sort"

// primaryTags 是主分类 tag 的固定顺序。
// 顺序与 texture2d_tag.json 生成时使用的词表保持一致，避免前端展示顺序漂移。
var primaryTags = []string{
	"UI界面", "逻辑状态", "建筑设施", "角色生物", "动画",
	"服饰外观", "资源物品", "环境背景", "特效", "其他",
}

// modifierTags 是修饰分类 tag 的固定顺序。
var modifierTags = []string{
	"编号变体", "动画帧", "高清", "遮罩", "本地化",
	"DLC", "图集", "关联Sprite", "引擎残留",
}

var tagRank map[string]int

func init() {
	tagRank = make(map[string]int, len(primaryTags)+len(modifierTags))
	for i, t := range primaryTags {
		tagRank[t] = i
	}
	for i, t := range modifierTags {
		tagRank[t] = len(primaryTags) + i
	}
}

// tagGroup 返回 tag 所属分组，用于左侧导航栏分区展示。
func tagGroup(tag string) string {
	switch {
	case containsString(modifierTags, tag):
		return "修饰分类"
	case containsString(primaryTags, tag):
		return "主分类"
	default:
		return "其他标签"
	}
}

// buildTagInfos 按固定词表顺序生成给前端使用的 tag 列表。
// 只返回在当前图片目录中命中的 tag；JSON 中额外出现的未知 tag 放在最后。
func buildTagInfos(counts map[string]int) []TagInfo {
	names := make([]string, 0, len(counts))
	for name, count := range counts {
		if count > 0 {
			names = append(names, name)
		}
	}

	sort.Slice(names, func(i, j int) bool {
		gi, gj := groupRank(tagGroup(names[i])), groupRank(tagGroup(names[j]))
		if gi != gj {
			return gi < gj
		}
		ri, oki := tagRank[names[i]]
		rj, okj := tagRank[names[j]]
		if oki && okj && ri != rj {
			return ri < rj
		}
		if oki != okj {
			return oki
		}
		return names[i] < names[j]
	})

	infos := make([]TagInfo, 0, len(names))
	for _, name := range names {
		infos = append(infos, TagInfo{
			Name:  name,
			Count: counts[name],
			Group: tagGroup(name),
		})
	}
	return infos
}

// normalizeTags 清理 tag：去空白、去重，并收集未知 tag 用于启动提示。
func normalizeTags(tags []string) ([]string, map[string]bool) {
	seen := make(map[string]bool, len(tags))
	unknown := make(map[string]bool)
	result := make([]string, 0, len(tags))

	for _, raw := range tags {
		tag := trimSpace(raw)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		result = append(result, tag)

		if _, ok := tagRank[tag]; !ok {
			unknown[tag] = true
		}
	}

	return result, unknown
}

func groupRank(group string) int {
	switch group {
	case "主分类":
		return 0
	case "修饰分类":
		return 1
	default:
		return 2
	}
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}
