package domain

// The side of its screen where the software a position was pasted from drew
// the player on roll. A display property of the position, never part of its
// identity (ADR-0001): the board reads it to draw the position as the source
// did when the user asks for it.
const (
	SourceMoverSideBottom = "bottom"
	SourceMoverSideTop    = "top"
)

// ValidSourceMoverSide reports whether side names a screen side; "" (no
// source orientation) is not one.
func ValidSourceMoverSide(side string) bool {
	return side == SourceMoverSideBottom || side == SourceMoverSideTop
}
