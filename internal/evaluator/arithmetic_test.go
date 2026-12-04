package evaluator

import "testing"

func TestEvaluateExpression(t *testing.T) {
	cases := []struct {
		name string
		expr string
		want float64
	}{
		{"乘法链", "3 * 12 * 6", 216},
		{"混合优先级", "18 * 4 + 12 * 3", 108},
		{"括号", "(2 + 3) * 4", 20},
		{"除法与小数", "10 / 4", 2.5},
		{"一元负号", "-3 + 5", 2},
		{"空白容错", " 7 *  8 ", 56},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := EvaluateExpression(tc.expr)
			if err != nil {
				t.Fatalf("EvaluateExpression(%q) 返回错误: %v", tc.expr, err)
			}
			if !numbersEqual(got, tc.want) {
				t.Fatalf("EvaluateExpression(%q) = %v, 期望 %v", tc.expr, got, tc.want)
			}
		})
	}
}

func TestEvaluateExpressionErrors(t *testing.T) {
	cases := []string{"", "1 +", "3 * (2 + 1", "4 / 0", "2 ^ 3", "1 2"}
	for _, expr := range cases {
		t.Run(expr, func(t *testing.T) {
			if _, err := EvaluateExpression(expr); err == nil {
				t.Fatalf("EvaluateExpression(%q) 应当返回错误", expr)
			}
		})
	}
}
