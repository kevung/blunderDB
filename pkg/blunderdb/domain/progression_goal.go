package domain

// ProgressionGoal is the PR a player aims for and the number of weeks they
// give themselves, as set on the Stats page. SetAt is the day it was set
// (YYYY-MM-DD).
type ProgressionGoal struct {
	Target float64 `json:"target"`
	Weeks  int     `json:"weeks"`
	SetAt  string  `json:"setAt"`
}
