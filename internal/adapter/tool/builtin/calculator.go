package builtin

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"numen/internal/core/tool"
)

// CalculatorToolHandler evaluates simple arithmetic expressions.
type CalculatorToolHandler struct{}

func (h *CalculatorToolHandler) Name() string { return "calculator" }

func (h *CalculatorToolHandler) Risk() tool.RiskLevel { return tool.RiskLow }

func (h *CalculatorToolHandler) Definition() tool.Definition {
	return tool.Definition{
		Name:        "calculator",
		Description: "Evaluate a simple arithmetic expression.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"expression": map[string]any{"type": "string", "description": "Arithmetic expression, e.g. 1+2*3"},
			},
			"required": []any{"expression"},
		},
		RiskLevel:        tool.RiskLow,
		Source:           tool.SourceBuiltin,
		EnabledByDefault: true,
	}
}

func (h *CalculatorToolHandler) Run(_ context.Context, input map[string]any) tool.Result {
	expr, _ := input["expression"].(string)
	expr = strings.ReplaceAll(expr, " ", "")
	if expr == "" {
		return tool.Error(tool.KindInvalid, "INVALID_ARGS", "expression is required")
	}
	v, err := evalExpr(expr)
	if err != nil {
		return tool.Error(tool.KindInvalid, "CALCULATE_FAILED", err.Error())
	}
	return tool.Success(map[string]any{"expression": expr, "result": v})
}

type exprParser struct {
	s string
	i int
}

func evalExpr(s string) (float64, error) {
	p := &exprParser{s: s}
	v, err := p.parseExpr()
	if err != nil {
		return 0, err
	}
	if p.i != len(p.s) {
		return 0, fmt.Errorf("unexpected character %q", p.s[p.i:])
	}
	return v, nil
}

func (p *exprParser) parseExpr() (float64, error) {
	v, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case '+':
			p.i++
			r, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			v += r
		case '-':
			p.i++
			r, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			v -= r
		default:
			return v, nil
		}
	}
	return v, nil
}

func (p *exprParser) parseTerm() (float64, error) {
	v, err := p.parseFactor()
	if err != nil {
		return 0, err
	}
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case '*':
			p.i++
			r, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			v *= r
		case '/':
			p.i++
			r, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			if r == 0 {
				return 0, fmt.Errorf("division by zero")
			}
			v /= r
		case '%':
			p.i++
			r, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			v = float64(int64(v) % int64(r))
		default:
			return v, nil
		}
	}
	return v, nil
}

func (p *exprParser) parseFactor() (float64, error) {
	if p.i >= len(p.s) {
		return 0, fmt.Errorf("unexpected end of expression")
	}
	c := p.s[p.i]
	if c == '-' {
		p.i++
		v, err := p.parseFactor()
		return -v, err
	}
	if c == '(' {
		p.i++
		v, err := p.parseExpr()
		if err != nil {
			return 0, err
		}
		if p.i >= len(p.s) || p.s[p.i] != ')' {
			return 0, fmt.Errorf("missing closing parenthesis")
		}
		p.i++
		return v, nil
	}
	if c == ')' {
		return 0, fmt.Errorf("unexpected closing parenthesis")
	}
	start := p.i
	for p.i < len(p.s) && (unicode.IsDigit(rune(p.s[p.i])) || p.s[p.i] == '.') {
		p.i++
	}
	if start == p.i {
		return 0, fmt.Errorf("expected number at %q", p.s[p.i:])
	}
	return strconv.ParseFloat(p.s[start:p.i], 64)
}
