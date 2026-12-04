package evaluator

import (
	"fmt"
	"strings"
	"unicode"
)

// tokenKind enumerates the arithmetic token types accepted by the parser.
type tokenKind int

const (
	tokenNumber tokenKind = iota
	tokenPlus
	tokenMinus
	tokenStar
	tokenSlash
	tokenLParen
	tokenRParen
	tokenEOF
)

type token struct {
	kind tokenKind
	text string
}

type lexer struct {
	input []rune
	pos   int
}

func (l *lexer) skipSpaces() {
	for l.pos < len(l.input) && unicode.IsSpace(l.input[l.pos]) {
		l.pos++
	}
}

func (l *lexer) next() (token, error) {
	l.skipSpaces()
	if l.pos >= len(l.input) {
		return token{kind: tokenEOF}, nil
	}
	ch := l.input[l.pos]
	switch ch {
	case '+':
		l.pos++
		return token{kind: tokenPlus, text: "+"}, nil
	case '-':
		l.pos++
		return token{kind: tokenMinus, text: "-"}, nil
	case '*':
		l.pos++
		return token{kind: tokenStar, text: "*"}, nil
	case '/':
		l.pos++
		return token{kind: tokenSlash, text: "/"}, nil
	case '(':
		l.pos++
		return token{kind: tokenLParen, text: "("}, nil
	case ')':
		l.pos++
		return token{kind: tokenRParen, text: ")"}, nil
	}
	if unicode.IsDigit(ch) || ch == '.' {
		start := l.pos
		dotSeen := false
		for l.pos < len(l.input) && (unicode.IsDigit(l.input[l.pos]) || l.input[l.pos] == '.') {
			if l.input[l.pos] == '.' {
				if dotSeen {
					return token{}, fmt.Errorf("数字包含多个小数点: %q", string(l.input[start:l.pos+1]))
				}
				dotSeen = true
			}
			l.pos++
		}
		return token{kind: tokenNumber, text: string(l.input[start:l.pos])}, nil
	}
	return token{}, fmt.Errorf("算式包含不支持的字符: %q", ch)
}

// errEOF lets parser loops distinguish clean end-of-input from real failures.
var errEOF = fmt.Errorf("EOF")

type parser struct {
	lexer  *lexer
	peeked *token
}

func (p *parser) take() (token, error) {
	if p.peeked != nil {
		t := *p.peeked
		p.peeked = nil
		return t, nil
	}
	return p.lexer.next()
}

func (p *parser) expect(kind tokenKind) error {
	t, err := p.take()
	if err != nil {
		return err
	}
	if t.kind != kind {
		if t.kind == tokenEOF {
			return fmt.Errorf("算式语法错误: 期望 %s，但输入已结束", tokenName(kind))
		}
		return fmt.Errorf("算式语法错误: 期望 %s，得到 %q", tokenName(kind), t.text)
	}
	return nil
}

// parseExpression handles additive operators: term (('+' | '-') term)*
func (p *parser) parseExpression() (float64, error) {
	value, err := p.parseTerm()
	if err != nil {
		return 0, err
	}
	for {
		token, err := p.take()
		if err == errEOF {
			return value, nil
		}
		if err != nil {
			return 0, err
		}
		switch token.kind {
		case tokenPlus:
			right, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			value += right
		case tokenMinus:
			right, err := p.parseTerm()
			if err != nil {
				return 0, err
			}
			value -= right
		default:
			p.peeked = &token
			return value, nil
		}
	}
}

// parseTerm handles multiplicative operators: factor (('*' | '/') factor)*
func (p *parser) parseTerm() (float64, error) {
	value, err := p.parseFactor()
	if err != nil {
		return 0, err
	}
	for {
		token, err := p.take()
		if err == errEOF {
			return value, nil
		}
		if err != nil {
			return 0, err
		}
		switch token.kind {
		case tokenStar:
			right, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			value *= right
		case tokenSlash:
			right, err := p.parseFactor()
			if err != nil {
				return 0, err
			}
			if right == 0 {
				return 0, fmt.Errorf("算式出现除以零")
			}
			value /= right
		default:
			p.peeked = &token
			return value, nil
		}
	}
}

// parseFactor handles unary signs, numbers and parenthesised expressions.
func (p *parser) parseFactor() (float64, error) {
	token, err := p.take()
	if err != nil {
		return 0, err
	}
	switch token.kind {
	case tokenNumber:
		var value float64
		if _, err := fmt.Sscanf(token.text, "%g", &value); err != nil {
			return 0, fmt.Errorf("无法解析数字 %q: %w", token.text, err)
		}
		return value, nil
	case tokenMinus:
		value, err := p.parseFactor()
		if err != nil {
			return 0, err
		}
		return -value, nil
	case tokenPlus:
		return p.parseFactor()
	case tokenLParen:
		value, err := p.parseExpression()
		if err != nil {
			return 0, err
		}
		if err := p.expect(tokenRParen); err != nil {
			return 0, err
		}
		return value, nil
	default:
		if token.kind == tokenEOF {
			return 0, fmt.Errorf("算式语法错误: 表达式提前结束")
		}
		return 0, fmt.Errorf("算式语法错误: 意外的 token %q", token.text)
	}
}

func tokenName(kind tokenKind) string {
	switch kind {
	case tokenNumber:
		return "数字"
	case tokenPlus:
		return "+"
	case tokenMinus:
		return "-"
	case tokenStar:
		return "*"
	case tokenSlash:
		return "/"
	case tokenLParen:
		return "("
	case tokenRParen:
		return ")"
	case tokenEOF:
		return "结束"
	default:
		return "未知 token"
	}
}

// EvaluateExpression evaluates an arithmetic expression built from numbers,
// + - * / and parentheses. The whole input must be consumed.
func EvaluateExpression(expr string) (float64, error) {
	trimmed := strings.TrimSpace(expr)
	if trimmed == "" {
		return 0, fmt.Errorf("算式为空")
	}
	p := &parser{lexer: &lexer{input: []rune(trimmed)}}
	value, err := p.parseExpression()
	if err != nil {
		return 0, err
	}
	// After a valid expression, only end-of-input is legal.
	token, err := p.take()
	if err != nil && err != errEOF {
		return 0, err
	}
	if err == nil && token.kind != tokenEOF {
		return 0, fmt.Errorf("算式存在无法解析的剩余部分: %q", trimmed)
	}
	return value, nil
}
