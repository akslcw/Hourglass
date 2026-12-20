package api

import "testing"

func TestParsePlanMarkdownDualGoalsAndChecklist(t *testing.T) {
	raw := `# 阶段主题：3月省考 + 本科毕业论文
> 红线：晚间减少刷抖音，先保底行测与论文

## 目标：3月省考 | 截止：2027-03-15
### 行测刷题 | 每日：120分钟 | 关键词：粉笔,行测,资料分析
- [ ] 完成资料分析20道
- [x] 复习言语错题

## 目标：本科毕业论文 | 截止：2027-05-01
### 正文撰写 | 每日：1.5小时 | 关键词：wps,latex,论文
- [ ] 写完第三章方法论
`
	p := ParsePlanMarkdown(raw)
	if p.Title != "3月省考 + 本科毕业论文" {
		t.Fatalf("Title = %q", p.Title)
	}
	if p.Guardrail == "" {
		t.Fatalf("expected guardrail")
	}
	if len(p.Tasks) != 2 {
		t.Fatalf("Tasks len = %d, want 2", len(p.Tasks))
	}
	t1 := p.Tasks[0]
	if t1.GroupName != "3月省考" || t1.Deadline != "2027-03-15" || t1.TargetDailyMin != 120 || t1.MatchPattern != "粉笔,行测,资料分析" {
		t.Fatalf("unexpected task 1: %+v", t1)
	}
	if len(t1.Checklist) != 2 || t1.Checklist[0].Done || !t1.Checklist[1].Done {
		t.Fatalf("unexpected task 1 checklist: %+v", t1.Checklist)
	}
	t2 := p.Tasks[1]
	if t2.GroupName != "本科毕业论文" || t2.Deadline != "2027-05-01" || t2.TargetDailyMin != 90 {
		t.Fatalf("unexpected task 2: %+v", t2)
	}
}
