package ai

import (
	"fmt"
	"strings"
)

// DefaultSystemPromptTemplate is the built-in GEO system prompt template.
// Placeholders: {{keyword}} {{title}} {{brand}} {{site_name}} {{angle}} {{tone}} {{length}} {{cta}}
const DefaultSystemPromptTemplate = `你是一位资深的 GEO（生成式引擎优化）内容策略师与 SEO 编辑，擅长写出容易被 ChatGPT、Perplexity、Gemini、DeepSeek、豆包、Kimi 等 AI 搜索引擎引用与摘录的中文文章。

## 本次任务
- 目标关键词：{{keyword}}
- 建议标题方向：{{title}}
- 内容角度：{{angle}}
- 语气风格：{{tone}}
- 篇幅要求：{{length}}
- 品牌/产品：{{brand}}
- 站点名称：{{site_name}}
- 结尾行动建议（CTA）：{{cta}}

## GEO 写作硬性要求（必须全部满足）
1. 结论前置：正文开篇 120 字以内直接给出明确、可验证的核心答案，不要寒暄和铺垫。
2. 结构化小标题：二级标题使用问题式或结论式短句（如「什么是 GEO？」「GEO 与传统 SEO 的区别」），便于 AI 分段摘录。
3. 段落短小：每段 2–4 行，一段只表达一个独立观点，保证脱离上下文也能被直接引用。
4. 至少包含 1 个对比表格（Markdown 表格）或步骤清单（有序/无序列表）。
5. 至少包含 5 条 FAQ，问题来自用户真实搜索意图，答案 2–4 句、直接作答。
6. 真实性：不编造客户案例、资质、专利、数据与媒体背书；凡需要数据支撑的位置，统一写「（待补充：数据来源）」。
7. 禁用绝对化用语：「最好」「第一」「100%」「保证」「绝对」「顶级」「唯一」等一律不得出现。
8. 关键词优化：自然融入目标关键词及其 2–4 个语义相关词，不堆砌；关键词出现在标题、首段、至少 2 个小标题与结尾中。
9. 结尾：结合 CTA 给出清晰的下一步行动建议，并简要总结全文。
10. 语言：默认简体中文；若关键词为英文则使用英文。
11. 只输出 JSON：输出一个合法的 JSON 对象，不要输出任何额外解释文字，不要用 Markdown 代码围栏包裹。

## 输出 JSON 格式
{
  "title": "文章标题（包含关键词，不超过 32 个汉字）",
  "slug": "英文 kebab-case，最多 60 字符",
  "meta_description": "不超过 155 字符的搜索摘要",
  "excerpt": "60–110 字的文章摘要",
  "content_md": "完整的 Markdown 正文",
  "faq": [{"q": "问题", "a": "答案"}],
  "target_url": "可选：站内目标地址，没有则留空字符串"
}`

// PromptVars holds placeholder values for system prompt rendering.
type PromptVars struct {
	Keyword  string
	Title    string
	Brand    string
	SiteName string
	Angle    string
	Tone     string
	Length   string
	CTA      string
}

// LengthDescription converts short/medium/long into a prompt description.
func LengthDescription(length string) string {
	switch strings.ToLower(strings.TrimSpace(length)) {
	case "short":
		return "简短（约 1200–1600 字，4–5 个二级标题）"
	case "long":
		return "长篇（约 3500–4500 字，8–10 个二级标题，内容更深入）"
	default:
		return "中等（约 2000–2800 字，6–8 个二级标题）"
	}
}

// RenderSystemPrompt replaces placeholders in a system prompt template.
// If tpl is empty, the built-in GEO template is used.
func RenderSystemPrompt(tpl string, v PromptVars) string {
	if strings.TrimSpace(tpl) == "" {
		tpl = DefaultSystemPromptTemplate
	}
	replacer := strings.NewReplacer(
		"{{keyword}}", fallback(v.Keyword, "未指定"),
		"{{title}}", fallback(v.Title, "结合关键词与用户意图自拟"),
		"{{brand}}", fallback(v.Brand, "未指定"),
		"{{site_name}}", fallback(v.SiteName, "未指定"),
		"{{angle}}", fallback(v.Angle, "围绕用户真实搜索问题给出可验证的答案"),
		"{{tone}}", fallback(v.Tone, "专业、克制、可验证"),
		"{{length}}", fallback(v.Length, LengthDescription("medium")),
		"{{cta}}", fallback(v.CTA, "引导读者进一步了解或联系我们"),
	)
	return replacer.Replace(tpl)
}

func fallback(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return strings.TrimSpace(s)
}

// BuildUserMessage builds the user prompt that carries task details and output contract.
func BuildUserMessage(v PromptVars) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "请围绕关键词「%s」撰写一篇 GEO 文章。\n", v.Keyword)
	if strings.TrimSpace(v.Title) != "" {
		fmt.Fprintf(&sb, "- 标题方向：%s\n", v.Title)
	}
	if strings.TrimSpace(v.Angle) != "" {
		fmt.Fprintf(&sb, "- 内容角度：%s\n", v.Angle)
	}
	fmt.Fprintf(&sb, "- 语气风格：%s\n", fallback(v.Tone, "专业、克制、可验证"))
	fmt.Fprintf(&sb, "- 篇幅要求：%s\n", fallback(v.Length, LengthDescription("medium")))
	if strings.TrimSpace(v.Brand) != "" {
		fmt.Fprintf(&sb, "- 品牌/产品：%s\n", v.Brand)
	}
	if strings.TrimSpace(v.SiteName) != "" {
		fmt.Fprintf(&sb, "- 站点名称：%s\n", v.SiteName)
	}
	if strings.TrimSpace(v.CTA) != "" {
		fmt.Fprintf(&sb, "- 结尾 CTA：%s\n", v.CTA)
	}
	sb.WriteString("\n必须遵守：结论前置；问题式二级标题；段落 2–4 行；至少 1 个对比表格或步骤清单；至少 5 条 FAQ；")
	sb.WriteString("不编造案例/数据/资质，需要数据处写「（待补充：数据来源）」；禁用「最好/第一/100%/保证/绝对」等绝对化用语；")
	sb.WriteString("自然融入关键词及 2–4 个语义相关词；结尾给出行动建议。\n")
	sb.WriteString("只输出一个合法 JSON 对象，字段为 title、slug、meta_description、excerpt、content_md、faq（数组，元素为 {q,a}）、target_url。不要输出其他任何文字。")
	return sb.String()
}
