package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	rt "github.com/DiDiDaDiDiDa/agent-runtime/labs/phase1-mini-loop/runtime"
)

// echoTool 是最简单的工具，用于验证链路通畅。
type echoTool struct{}

func (t *echoTool) Spec() rt.ToolSpec {
	return rt.ToolSpec{
		Name:        "echo",
		Description: "回显输入的文本。当你需要确认工具链路是否正常时使用。",
		Schema: json.RawMessage(`{
  "type": "object",
  "properties": {"m": {"type": "string", "description": "要回显的文本"}},
  "required": ["m"]
}`),
		Idempotent: true,
	}
}

func (t *echoTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	var in struct {
		M string `json:"m"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", rt.NewModelOutputError("tool.bad_args", "参数不是合法 JSON 对象", err)
	}
	if in.M == "" {
		return "", rt.NewModelOutputError("tool.bad_args", "字段 m 不能为空", nil)
	}
	return in.M, nil
}

// calculatorTool 计算简单四则表达式。
//
// 刻意只支持 + - * / 和括号：目的是练 Runtime，不是练 parser。
// 它是纯函数，所以 Idempotent=true，恢复时可安全重试。
type calculatorTool struct{}

func (t *calculatorTool) Spec() rt.ToolSpec {
	return rt.ToolSpec{
		Name: "calculator",
		Description: "计算四则运算表达式，支持 + - * / 和括号。" +
			"当你需要精确的算术结果时使用，不要自己心算。",
		Schema: json.RawMessage(`{
  "type": "object",
  "properties": {"expr": {"type": "string", "description": "如 (23*17+5)/2"}},
  "required": ["expr"]
}`),
		Idempotent: true,
	}
}

func (t *calculatorTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	var in struct {
		Expr string `json:"expr"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", rt.NewModelOutputError("tool.bad_args", "参数不是合法 JSON 对象", err)
	}
	v, err := evalExpr(in.Expr)
	if err != nil {
		// 表达式写错是模型的问题 → 喂回去让它改
		return "", rt.NewModelOutputError("tool.bad_expr",
			fmt.Sprintf("无法计算 %q: %v", in.Expr, err), err)
	}
	return strconv.FormatFloat(v, 'f', -1, 64), nil
}

// ---------- 极简递归下降求值器 ----------

type parser struct {
	s   string
	pos int
}

func evalExpr(s string) (float64, error) {
	p := &parser{s: strings.ReplaceAll(s, " ", "")}
	if p.s == "" {
		return 0, fmt.Errorf("表达式为空")
	}
	v, err := p.parseSum()
	if err != nil {
		return 0, err
	}
	if p.pos != len(p.s) {
		return 0, fmt.Errorf("位置 %d 处有多余字符 %q", p.pos, p.s[p.pos:])
	}
	return v, nil
}

func (p *parser) parseSum() (float64, error) {
	v, err := p.parseProduct()
	if err != nil {
		return 0, err
	}
	for p.pos < len(p.s) && (p.s[p.pos] == '+' || p.s[p.pos] == '-') {
		op := p.s[p.pos]
		p.pos++
		rhs, err := p.parseProduct()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			v += rhs
		} else {
			v -= rhs
		}
	}
	return v, nil
}

func (p *parser) parseProduct() (float64, error) {
	v, err := p.parseAtom()
	if err != nil {
		return 0, err
	}
	for p.pos < len(p.s) && (p.s[p.pos] == '*' || p.s[p.pos] == '/') {
		op := p.s[p.pos]
		p.pos++
		rhs, err := p.parseAtom()
		if err != nil {
			return 0, err
		}
		if op == '*' {
			v *= rhs
		} else {
			if rhs == 0 {
				return 0, fmt.Errorf("除以零")
			}
			v /= rhs
		}
	}
	return v, nil
}

func (p *parser) parseAtom() (float64, error) {
	if p.pos >= len(p.s) {
		return 0, fmt.Errorf("表达式在位置 %d 意外结束", p.pos)
	}
	if p.s[p.pos] == '-' { // 一元负号
		p.pos++
		v, err := p.parseAtom()
		return -v, err
	}
	if p.s[p.pos] == '(' {
		p.pos++
		v, err := p.parseSum()
		if err != nil {
			return 0, err
		}
		if p.pos >= len(p.s) || p.s[p.pos] != ')' {
			return 0, fmt.Errorf("缺少右括号")
		}
		p.pos++
		return v, nil
	}
	start := p.pos
	for p.pos < len(p.s) && (p.s[p.pos] == '.' || (p.s[p.pos] >= '0' && p.s[p.pos] <= '9')) {
		p.pos++
	}
	if start == p.pos {
		return 0, fmt.Errorf("位置 %d 处期望数字，得到 %q", p.pos, p.s[p.pos])
	}
	return strconv.ParseFloat(p.s[start:p.pos], 64)
}
