package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/kar1hsu/TokenDock/internal/usage"
)

// Round only after aggregation. A nonzero answer should never look free.
func dollars(n int64) string {
	if n > 0 && n < 100_000 {
		return "<$0.0001"
	}
	if n > 0 && n < 1_000_000_000 {
		part := (n + 50_000) / 100_000
		if part < 10000 {
			return fmt.Sprintf("$0.%02d", part/100) + strings.TrimRight(fmt.Sprintf("%02d", part%100), "0")
		}
	}
	cents := n / 10_000_000
	if n%10_000_000 >= 5_000_000 {
		cents++
	}
	return fmt.Sprintf("$%s.%02d", number(cents/100), cents%100)
}

func costText(c usage.Estimate) string {
	if c.Overflow || c.Priced == 0 {
		return "—"
	}
	amount := dollars(c.NanoUSD())
	if c.Unpriced > 0 || c.Partial {
		amount += "*"
	}
	return amount
}

func costHint(c usage.Estimate) string {
	switch {
	case c.Overflow:
		return "用量超出可估算范围。"
	case c.Priced == 0 && c.Unpriced > 0:
		return fmt.Sprintf("缺少可用的模型价格，%d 条记录仅计入 Token 用量。", c.Unpriced)
	case c.Priced == 0:
		return "等待用量记录。"
	}
	hint := fmt.Sprintf("预估费用  %s  ·  标准 API 价（美元）\n普通输入  %s   ·   输出  %s\n缓存读取  %s   ·   缓存写入  %s", dollars(c.NanoUSD()), dollars(c.Input), dollars(c.Output), dollars(c.Read), dollars(c.Write))
	hint += fmt.Sprintf("\n%d / %d 条用量记录已定价", c.Priced, c.Priced+c.Unpriced)
	if c.Unpriced > 0 {
		hint += fmt.Sprintf("，* 不含 %d 条未定价记录", c.Unpriced)
	}
	if c.Partial {
		hint += "\n* 部分响应缺少完整用量。"
	}
	if c.MissingRead {
		hint += "\n缺少缓存读取明细的输入按普通输入计。"
	}
	if c.Write > 0 {
		hint += "\n缓存写入按短时单价估算。"
	}
	return hint + "\n本地价表 " + usage.PriceDate + " · 仅供参考，实际扣费以账单为准。"
}

// Small, stable secondary text beside a total. Never open a new page
// or move the current speed selection to explain a price.
func costSummary(label string, c usage.Estimate) {
	ui.Row().Style(row, s.Gap(6)).Tooltip(costHint(c)).Children(func() {
		word(label, 12, s.Regular, muted)
		display := costText(c)
		if c.Unpriced > 0 && c.Priced == 0 {
			display = "未定价"
		}
		word(display, 13, s.Semibold, bodyText).Style(num)
		if c.Priced > 0 && c.Unpriced > 0 {
			word("部分", 10, s.Medium, warning).Style(s.Padding(1, 4), s.Background(field), s.Radius(4))
		}
	})
}
