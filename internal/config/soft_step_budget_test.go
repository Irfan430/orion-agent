package config

import "testing"

// M-H7: soft_step_budget 0 = default; 1-200 valid; negative =
// off (fix round 1, F4); absurd rejected as a typo, like max_steps.
func TestSoftStepBudgetValidation(t *testing.T) {
	for _, v := range []int{-5, -1, 0, 1, 8, 200} {
		c := Default()
		c.SoftStepBudget = v
		if err := c.Validate(); err != nil {
			t.Errorf("soft_step_budget=%d: unexpected error %v", v, err)
		}
	}
	for _, v := range []int{201, 100000} {
		c := Default()
		c.SoftStepBudget = v
		if err := c.Validate(); err == nil {
			t.Errorf("soft_step_budget=%d: expected validation error", v)
		}
	}
}
